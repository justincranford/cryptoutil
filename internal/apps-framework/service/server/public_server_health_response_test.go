// Copyright (c) 2025-2026 Justin Cranford.
package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	http "net/http"
	"strings"
	"testing"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

type failingHealthBody struct {
	closed bool
}

func (*failingHealthBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (body *failingHealthBody) Close() error {
	body.closed = true

	return nil
}

func TestPublicHealthResponseRetriesAndCancellation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		status  int
		readErr bool
		doErr   bool
		recover bool
		wantErr string
	}{
		{name: "read error", readErr: true, wantErr: "read local public health response"},
		{name: "non healthy status", status: http.StatusServiceUnavailable, wantErr: "HTTP 503"},
		{name: "request error", doErr: true, wantErr: "request failed"},
		{name: "retry becomes healthy", status: http.StatusServiceUnavailable, recover: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			calls := 0
			body := &failingHealthBody{}

			err := checkPublicHealthResponse(ctx, "https://localhost/", func(request *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodGet, request.Method)

				calls++

				if !tc.recover {
					cancel()
				}

				if tc.doErr {
					return nil, errors.New("injected transport error")
				}

				status := tc.status
				if tc.recover && calls > 1 {
					status = http.StatusOK
				}

				response := &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(""))}
				if tc.readErr {
					response.Body = body
				}

				return response, nil
			})
			if tc.recover {
				require.NoError(t, err)
				require.Equal(t, 2, calls)
			} else {
				require.ErrorIs(t, err, context.Canceled)
				require.ErrorContains(t, err, tc.wantErr)
			}

			if tc.readErr {
				require.True(t, body.closed)
			}
		})
	}
}

func TestPublicHealthResponseRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	err := checkPublicHealthResponse(t.Context(), "://invalid", func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid URL must not reach the transport")

		return nil, nil
	})
	require.ErrorContains(t, err, "create local public health request")
}

func TestPublicProbeServerName(t *testing.T) {
	t.Parallel()

	const (
		unavailable = "unavailable"
	)

	tests := []struct {
		name    string
		config  *tls.Config
		want    string
		wantErr string
	}{
		{name: "no certificates", config: &tls.Config{}, wantErr: unavailable},
		{name: "empty chain", config: &tls.Config{Certificates: []tls.Certificate{{}}}, wantErr: unavailable},
		{name: "invalid DER", config: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{{1}}}}}, wantErr: "parse public"},
		{name: "DNS", config: probeTLSConfig(&x509.Certificate{DNSNames: []string{cryptoutilSharedMagic.HostnameLocalhost}}), want: cryptoutilSharedMagic.HostnameLocalhost},
		{name: "IP", config: probeTLSConfig(&x509.Certificate{IPAddresses: []net.IP{net.ParseIP(cryptoutilSharedMagic.IPv4Loopback)}}), want: cryptoutilSharedMagic.IPv4Loopback},
		{name: "no SAN", config: probeTLSConfig(&x509.Certificate{}), wantErr: "no DNS or IP"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := publicProbeServerName(tc.config)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.want, got)
			}
		})
	}
}

func probeTLSConfig(leaf *x509.Certificate) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{{1}}, Leaf: leaf}}}
}

func TestPublicServerCheckResponsiveInvalidTrust(t *testing.T) {
	t.Parallel()

	const unconfiguredTrust = "trust is not configured"

	tests := []struct {
		name     string
		material *cryptoutilAppsFrameworkServiceConfig.TLSMaterial
		wantErr  string
	}{
		{name: "no material", wantErr: unconfiguredTrust},
		{name: "no root pool", material: &cryptoutilAppsFrameworkServiceConfig.TLSMaterial{Config: &tls.Config{}}, wantErr: unconfiguredTrust},
		{name: "no TLS config", material: &cryptoutilAppsFrameworkServiceConfig.TLSMaterial{RootCAPool: x509.NewCertPool()}, wantErr: unconfiguredTrust},
		{name: "no certificate", material: &cryptoutilAppsFrameworkServiceConfig.TLSMaterial{RootCAPool: x509.NewCertPool(), Config: &tls.Config{}}, wantErr: "certificate is unavailable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := &PublicServerBase{actualPort: 1, tlsMaterial: tc.material}
			require.ErrorContains(t, server.CheckResponsive(t.Context()), tc.wantErr)
		})
	}
}
