// Copyright (c) 2025-2026 Justin Cranford.
//

//go:build e2e

package test_orch_e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	http "net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

// LoadCACertPool reads a PEM CA cert file and returns an x509.CertPool.
func LoadCACertPool(t *testing.T, caPath string) *x509.CertPool {
	t.Helper()

	caPEM, err := os.ReadFile(caPath) //nolint:gosec // CA cert path from trusted test config.
	require.NoError(t, err, "read CA cert %q", caPath)

	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(caPEM), "parse CA cert from %q", caPath)

	return pool
}

// LoadClientCert reads a PEM cert+key pair for mTLS.
func LoadClientCert(t *testing.T, certPath, keyPath string) tls.Certificate {
	t.Helper()

	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	require.NoError(t, err, "load client cert %q / %q", certPath, keyPath)

	return cert
}

// WaitForOTelHealth polls the OTel Collector lifecycle endpoint over verified mTLS.
func WaitForOTelHealth(t *testing.T, spec TLSPSIDSpec, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().UTC().Add(timeout)
	healthURL := spec.OTelHealthURL()

	client := newOTelHealthClient(
		t,
		spec,
		tls.VersionTLS13,
		0,
		spec.OTelHealthClientCertPath,
		spec.OTelHealthClientKeyPath,
	)
	defer client.CloseIdleConnections()

	var lastErr string

	for remaining := time.Until(deadline); remaining > 0; remaining = time.Until(deadline) {
		requestTimeout := cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout
		if remaining < requestTimeout {
			requestTimeout = remaining
		}

		statusCode, tlsVersion, err := doHealthRequest(client, healthURL, requestTimeout)
		switch {
		case err != nil:
			lastErr = err.Error()
		case statusCode == http.StatusOK:
			require.Equal(t, uint16(tls.VersionTLS13), tlsVersion, "OTel health endpoint must use TLS 1.3")

			return
		default:
			lastErr = fmt.Sprintf("HTTP %d", statusCode)
		}

		sleepForHealthPoll(deadline)
	}

	t.Fatalf("OTel Collector did not become healthy within %s at %s: %s", timeout, healthURL, lastErr)
}

// WaitForGrafanaHealth polls the Grafana HTTPS health endpoint until it returns 200.
func WaitForGrafanaHealth(t *testing.T, spec TLSPSIDSpec, timeout time.Duration) {
	t.Helper()

	caPool := LoadCACertPool(t, spec.PublicCACertPath)

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    caPool,
		},
		DisableKeepAlives: true,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout,
	}

	healthURL := fmt.Sprintf("https://127.0.0.1:%d/api/health", spec.GrafanaUIPort)
	deadline := time.Now().UTC().Add(timeout)

	for time.Now().UTC().Before(deadline) {
		resp, err := client.Get(healthURL) //nolint:noctx // Simple health poll, no context needed.
		if err == nil {
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return
			}
		}

		time.Sleep(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	}

	t.Fatalf("Grafana did not become healthy within %s at %s", timeout, healthURL)
}

// WaitForAppsHealthy waits for all app variants in the spec to become reachable over HTTPS.
func WaitForAppsHealthy(t *testing.T, spec TLSPSIDSpec, timeout time.Duration) {
	t.Helper()

	caPool := LoadCACertPool(t, spec.PublicCACertPath)

	for _, v := range spec.AppVariants {
		clientCert := LoadClientCert(t, v.ClientCertPath, v.ClientKeyPath)

		transport := &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:   tls.VersionTLS13,
				RootCAs:      caPool,
				Certificates: []tls.Certificate{clientCert},
			},
			DisableKeepAlives: true,
		}

		client := &http.Client{
			Transport: transport,
			Timeout:   cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout,
		}

		healthURL := fmt.Sprintf("https://127.0.0.1:%d%s", v.PublicPort, spec.AppHealthEndpoint)
		deadline := time.Now().UTC().Add(timeout)

		for time.Now().UTC().Before(deadline) {
			resp, err := client.Get(healthURL) //nolint:noctx // Simple health poll, no context needed.
			if err == nil {
				_ = resp.Body.Close()

				if resp.StatusCode == http.StatusOK {
					break
				}
			}

			time.Sleep(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
		}

		if time.Now().UTC().After(deadline) {
			require.Failf(t, "app did not become healthy",
				"app %q did not become healthy within %s at %s", v.Name, timeout, healthURL)
		}
	}
}

// WaitForStack waits for OTel, Grafana, and all app variants to become healthy.
func WaitForStack(ctx context.Context, t *testing.T, spec TLSPSIDSpec) { //nolint:revive // ctx passed for future use.
	t.Helper()
	WaitForOTelHealth(t, spec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	WaitForGrafanaHealth(t, spec, cryptoutilSharedMagic.GrafanaTLSE2EHealthTimeout)
	WaitForAppsHealthy(t, spec, cryptoutilSharedMagic.FullPipelineTLSE2ETimeout)
}

func newOTelHealthClient(
	t *testing.T,
	spec TLSPSIDSpec,
	minVersion, maxVersion uint16,
	clientCertPath, clientKeyPath string,
) *http.Client {
	t.Helper()

	tlsConfig := &tls.Config{
		MinVersion: minVersion,
		MaxVersion: maxVersion,
		RootCAs:    LoadCACertPool(t, spec.PublicCACertPath),
		ServerName: spec.OTelServiceName,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 || state.PeerCertificates[0].Subject.CommonName != spec.OTelServerCertCN {
				return fmt.Errorf("OTel health endpoint presented an unexpected server identity")
			}

			return nil
		},
	}

	if clientCertPath != "" || clientKeyPath != "" {
		require.NotEmpty(t, clientCertPath, "OTel health client certificate path is required with its key")
		require.NotEmpty(t, clientKeyPath, "OTel health client key path is required with its certificate")
		clientCert := LoadClientCert(t, clientCertPath, clientKeyPath)
		// Force presentation even when the server does not advertise this issuer.
		tlsConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &clientCert, nil
		}
	}

	return &http.Client{
		Transport: &http.Transport{
			Proxy:             nil,
			TLSClientConfig:   tlsConfig,
			DisableKeepAlives: true,
		},
		Timeout: cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func doHealthRequest(client *http.Client, healthURL string, timeout time.Duration) (int, uint16, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("create health request: %w", err)
	}

	response, err := client.Do(request)
	if response != nil {
		defer func() { _ = response.Body.Close() }()
	}

	if err != nil {
		return 0, 0, fmt.Errorf("OTel health request failed: %w", err)
	}

	var tlsVersion uint16
	if response.TLS != nil {
		tlsVersion = response.TLS.Version
	}

	return response.StatusCode, tlsVersion, nil
}

// AssertOTelHealthTLSRejections verifies the Collector lifecycle endpoint's TLS policy.
func AssertOTelHealthTLSRejections(t *testing.T, spec TLSPSIDSpec) {
	t.Helper()

	require.NotEmpty(t, spec.AppVariants, "an application client certificate is required for the untrusted-client test")

	tests := []struct {
		name           string
		minVersion     uint16
		maxVersion     uint16
		clientCertPath string
		clientKeyPath  string
	}{
		{
			name:           "TLS 1.2",
			minVersion:     tls.VersionTLS12,
			maxVersion:     tls.VersionTLS12,
			clientCertPath: spec.OTelHealthClientCertPath,
			clientKeyPath:  spec.OTelHealthClientKeyPath,
		},
		{
			name:       "missing client certificate",
			minVersion: tls.VersionTLS13,
			maxVersion: tls.VersionTLS13,
		},
		{
			name:           "untrusted client certificate",
			minVersion:     tls.VersionTLS13,
			maxVersion:     tls.VersionTLS13,
			clientCertPath: spec.AppVariants[0].ClientCertPath,
			clientKeyPath:  spec.AppVariants[0].ClientKeyPath,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client := newOTelHealthClient(
				t,
				spec,
				testCase.minVersion,
				testCase.maxVersion,
				testCase.clientCertPath,
				testCase.clientKeyPath,
			)
			defer client.CloseIdleConnections()

			_, _, err := doHealthRequest(client, spec.OTelHealthURL(), cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout)
			require.Error(t, err, "OTel health endpoint must reject %s", testCase.name)
			require.Contains(t, strings.ToLower(err.Error()), cryptoutilSharedMagic.TLSName, "rejection of %s must be a TLS error", testCase.name)
		})
	}
}

func sleepForHealthPoll(deadline time.Time) {
	sleepDuration := cryptoutilSharedMagic.KMSE2EHealthPollInterval
	if remaining := time.Until(deadline); remaining < sleepDuration {
		sleepDuration = remaining
	}

	if sleepDuration > 0 {
		time.Sleep(sleepDuration)
	}
}
