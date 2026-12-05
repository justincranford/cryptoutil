// Copyright (c) 2025-2026 Justin Cranford.
//

package telemetry

import (
	"context"
	ecdsa "crypto/ecdsa"
	"crypto/elliptic"
	crand "crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
	stdoutLogExporter "log/slog"

	"github.com/stretchr/testify/require"
)

const (
	testFailedParseOTLPCACertErr    = "failed to parse OTLP CA cert PEM"
	testMalformedOTLPCACertContents = "definitely not a CA PEM"
)

func TestBuildOTLPTLSConfig_ErrorAndSuccessPaths(t *testing.T) {
	t.Parallel()

	certFile, keyFile, caFile := writeTestOTLPTLSFiles(t)
	missingFile := filepath.Join(t.TempDir(), "missing.pem")
	malformedCAFile := filepath.Join(t.TempDir(), "malformed-ca.pem")
	require.NoError(t, os.WriteFile(malformedCAFile, []byte(testMalformedOTLPCACertContents), 0o600))

	tests := []struct {
		name      string
		settings  *TelemetrySettings
		wantError string
	}{
		{
			name: "client certificate missing",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: missingFile,
				OTLPTLSKeyFile:  missingFile,
			},
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name: "CA certificate missing",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: certFile,
				OTLPTLSKeyFile:  keyFile,
				OTLPTLSCAFile:   missingFile,
			},
			wantError: testFailedReadOTLPCACertErr,
		},
		{
			name: "CA certificate malformed",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: certFile,
				OTLPTLSKeyFile:  keyFile,
				OTLPTLSCAFile:   malformedCAFile,
			},
			wantError: testFailedParseOTLPCACertErr,
		},
		{
			name: "valid mTLS material",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: certFile,
				OTLPTLSKeyFile:  keyFile,
				OTLPTLSCAFile:   caFile,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			config, err := buildOTLPTLSConfig(tc.settings)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				require.Nil(t, config)

				return
			}

			require.NoError(t, err)
			require.Equal(t, uint16(tls.VersionTLS13), config.MinVersion)
			require.False(t, config.InsecureSkipVerify)
			require.Len(t, config.Certificates, 1)
			require.NotNil(t, config.RootCAs)
		})
	}
}

func TestBuildOTLPGRPCCredentials_ErrorAndSuccessPaths(t *testing.T) {
	t.Parallel()

	certFile, keyFile, caFile := writeTestOTLPTLSFiles(t)
	missingFile := filepath.Join(t.TempDir(), "missing.pem")

	tests := []struct {
		name     string
		settings *TelemetrySettings
		wantErr  string
	}{
		{name: "certificate omitted", settings: &TelemetrySettings{}},
		{
			name: "invalid certificate material",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: missingFile,
				OTLPTLSKeyFile:  missingFile,
			},
			wantErr: "failed to load OTLP client cert/key",
		},
		{
			name: "valid certificate material",
			settings: &TelemetrySettings{
				OTLPTLSCertFile: certFile,
				OTLPTLSKeyFile:  keyFile,
				OTLPTLSCAFile:   caFile,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			credentials, err := buildOTLPGRPCCredentials(tc.settings)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.Nil(t, credentials)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, credentials)
		})
	}
}

func TestInitOTLPProviders_InvalidConfiguration(t *testing.T) {
	t.Parallel()

	const (
		invalidEndpointErr = "failed to parse OTLP endpoint"
	)

	slogger := stdoutLogExporter.New(stdoutLogExporter.NewTextHandler(io.Discard, nil))
	missingFile := filepath.Join(t.TempDir(), "missing.pem")

	tests := []struct {
		name      string
		endpoint  string
		certFile  string
		wantError string
	}{
		{
			name:      "invalid logs protocol",
			endpoint:  testUnsupportedFTPEndpoint,
			wantError: invalidEndpointErr,
		},
		{
			name:      "invalid metrics protocol",
			endpoint:  testUnsupportedFTPEndpoint,
			wantError: invalidEndpointErr,
		},
		{
			name:      "invalid traces protocol",
			endpoint:  testUnsupportedFTPEndpoint,
			wantError: invalidEndpointErr,
		},
		{
			name:      "invalid HTTPS logs client certificate",
			endpoint:  testHTTPSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name:      "invalid HTTPS metrics client certificate",
			endpoint:  testHTTPSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name:      "invalid HTTPS traces client certificate",
			endpoint:  testHTTPSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name:      "invalid gRPC logs client certificate",
			endpoint:  testGRPCSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name:      "invalid gRPC metrics client certificate",
			endpoint:  testGRPCSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
		{
			name:      "invalid gRPC traces client certificate",
			endpoint:  testGRPCSEndpoint,
			certFile:  missingFile,
			wantError: testInvalidOTLPClientCertErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := NewTestTelemetrySettings("test_invalid_otlp")
			settings.OTLPEnabled = true
			settings.OTLPEndpoint = tc.endpoint
			settings.OTLPTLSCertFile = tc.certFile
			settings.OTLPTLSKeyFile = tc.certFile

			switch {
			case strings.Contains(tc.name, "logs"):
				_, _, err := initLogger(context.Background(), settings)
				require.ErrorContains(t, err, tc.wantError)
			case strings.Contains(tc.name, "metrics"):
				_, err := initMetrics(context.Background(), slogger, settings, nil)
				require.ErrorContains(t, err, tc.wantError)
			default:
				_, err := initTraces(context.Background(), slogger, settings, nil)
				require.ErrorContains(t, err, tc.wantError)
			}
		})
	}
}

func TestTelemetryInitializers_ApplyMTLSCredentials(t *testing.T) {
	t.Parallel()

	certFile, keyFile, caFile := writeTestOTLPTLSFiles(t)

	tests := []struct {
		name        string
		endpoint    string
		otlpEnabled bool
	}{
		{name: testTelemetryProtocolHTTPS, endpoint: testHTTPSEndpoint, otlpEnabled: true},
		{name: testTelemetryProtocolGRPCS, endpoint: testGRPCSEndpoint, otlpEnabled: true},
		{name: "gRPCS mTLS", endpoint: "grpcs://localhost:4317", otlpEnabled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			settings := NewTestTelemetrySettings("test_mtls_" + tc.name)
			settings.OTLPEnabled = tc.otlpEnabled
			settings.OTLPEndpoint = tc.endpoint
			settings.OTLPTLSCertFile = certFile
			settings.OTLPTLSKeyFile = keyFile
			settings.OTLPTLSCAFile = caFile

			logger, logsProvider, err := initLogger(ctx, settings)
			require.NoError(t, err)
			require.NotNil(t, logger)

			slogger := stdoutLogExporter.New(stdoutLogExporter.NewTextHandler(io.Discard, nil))
			metricsProvider, err := initMetrics(ctx, slogger, settings, nil)
			require.NoError(t, err)
			require.NotNil(t, metricsProvider)

			tracesProvider, err := initTraces(ctx, slogger, settings, nil)
			require.NoError(t, err)
			require.NotNil(t, tracesProvider)

			if tc.otlpEnabled {
				counter, counterErr := metricsProvider.Meter(t.Name()).Int64Counter("test.counter")
				require.NoError(t, counterErr)
				counter.Add(ctx, 1)

				_, span := tracesProvider.Tracer(t.Name()).Start(ctx, "test-span")
				span.End()

				canceledCtx, cancel := context.WithCancel(ctx)
				cancel()
				require.ErrorIs(t, metricsProvider.ForceFlush(canceledCtx), context.Canceled)
				require.ErrorIs(t, tracesProvider.ForceFlush(canceledCtx), context.Canceled)

				for _, shutdown := range []func(context.Context) error{
					logsProvider.Shutdown,
					metricsProvider.Shutdown,
					tracesProvider.Shutdown,
				} {
					if shutdownErr := shutdown(canceledCtx); shutdownErr != nil {
						require.ErrorIs(t, shutdownErr, context.Canceled)
					}
				}

				return
			}

			require.NoError(t, logsProvider.Shutdown(ctx))
			require.NoError(t, metricsProvider.Shutdown(ctx))
			require.NoError(t, tracesProvider.Shutdown(ctx))
		})
	}
}

func TestNewTelemetryService_OTLPDisabledTLSConfiguration(t *testing.T) {
	t.Parallel()

	certFile, keyFile, caFile := writeTestOTLPTLSFiles(t)
	missingFile := filepath.Join(t.TempDir(), "missing.pem")
	malformedCAFile := filepath.Join(t.TempDir(), "malformed-ca.pem")
	require.NoError(t, os.WriteFile(malformedCAFile, []byte(testMalformedOTLPCACertContents), 0o600))

	const incompleteTLSConfigurationErr = "incomplete OTLP TLS configuration"

	tests := []struct {
		name     string
		endpoint string
		certFile string
		keyFile  string
		caFile   string
		wantErr  string
	}{
		{
			name:     "HTTPS invalid configured client certificate",
			endpoint: testHTTPSEndpoint,
			certFile: missingFile,
			keyFile:  missingFile,
			caFile:   caFile,
			wantErr:  testInvalidOTLPClientCertErr,
		},
		{
			name:     "HTTPS missing configured CA certificate",
			endpoint: testHTTPSEndpoint,
			certFile: certFile,
			keyFile:  keyFile,
			caFile:   missingFile,
			wantErr:  testFailedReadOTLPCACertErr,
		},
		{
			name:     "HTTPS missing configured client key",
			endpoint: testHTTPSEndpoint,
			certFile: certFile,
			caFile:   caFile,
			wantErr:  incompleteTLSConfigurationErr,
		},
		{
			name:     "HTTPS missing configured CA",
			endpoint: testHTTPSEndpoint,
			certFile: certFile,
			keyFile:  keyFile,
			wantErr:  incompleteTLSConfigurationErr,
		},
		{
			name:     "HTTPS CA-only configuration",
			endpoint: testHTTPSEndpoint,
			caFile:   caFile,
			wantErr:  incompleteTLSConfigurationErr,
		},
		{
			name:     "HTTPS key-only configuration",
			endpoint: testHTTPSEndpoint,
			keyFile:  keyFile,
			wantErr:  incompleteTLSConfigurationErr,
		},
		{
			name:     "gRPCS missing configured client certificate",
			endpoint: testGRPCSEndpoint,
			certFile: missingFile,
			keyFile:  missingFile,
			caFile:   caFile,
			wantErr:  testInvalidOTLPClientCertErr,
		},
		{
			name:     "HTTP missing configured client certificate",
			endpoint: testHTTPEndpoint,
			keyFile:  keyFile,
			caFile:   caFile,
			wantErr:  incompleteTLSConfigurationErr,
		},
		{
			name:     "HTTP malformed configured CA",
			endpoint: testHTTPEndpoint,
			certFile: certFile,
			keyFile:  keyFile,
			caFile:   malformedCAFile,
			wantErr:  testFailedParseOTLPCACertErr,
		},
		{
			name:     "disabled HTTP export without TLS configuration",
			endpoint: testHTTPEndpoint,
		},
		{
			name:     "disabled HTTPS export with system CA mode",
			endpoint: testHTTPSEndpoint,
		},
		{
			name:     "disabled HTTPS export with valid TLS configuration",
			endpoint: testHTTPSEndpoint,
			certFile: certFile,
			keyFile:  keyFile,
			caFile:   caFile,
		},
		{
			name:     "disabled HTTP export validates valid TLS configuration",
			endpoint: testHTTPEndpoint,
			certFile: certFile,
			keyFile:  keyFile,
			caFile:   caFile,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := NewTestTelemetrySettings("test_otlp_disabled_tls")
			settings.OTLPEnabled = false
			settings.OTLPEndpoint = tc.endpoint
			settings.OTLPTLSCertFile = tc.certFile
			settings.OTLPTLSKeyFile = tc.keyFile
			settings.OTLPTLSCAFile = tc.caFile

			service, err := NewTelemetryService(context.Background(), settings)
			if tc.wantErr != "" {
				require.Nil(t, service)
				require.ErrorContains(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, service)
			service.Shutdown()
		})
	}
}

func TestTelemetryInitializers_InsecureProtocols(t *testing.T) {
	t.Parallel()

	slogger := stdoutLogExporter.New(stdoutLogExporter.NewTextHandler(io.Discard, nil))
	tests := []struct {
		name     string
		endpoint string
	}{
		{name: testTelemetryProtocolHTTP, endpoint: testHTTPEndpoint},
		{name: testTelemetryProtocolGRPC, endpoint: testGRPCEndpoint},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			settings := NewTestTelemetrySettings("test_insecure_" + tc.name)
			settings.OTLPEnabled = true
			settings.OTLPEndpoint = tc.endpoint

			logger, logsProvider, err := initLogger(ctx, settings)
			require.NoError(t, err)
			require.NotNil(t, logger)

			metricsProvider, err := initMetrics(ctx, slogger, settings, nil)
			require.NoError(t, err)
			require.NotNil(t, metricsProvider)

			tracesProvider, err := initTraces(ctx, slogger, settings, nil)
			require.NoError(t, err)
			require.NotNil(t, tracesProvider)

			canceledCtx, cancel := context.WithCancel(ctx)
			cancel()
			t.Cleanup(func() {
				if shutdownErr := logsProvider.Shutdown(canceledCtx); shutdownErr != nil {
					require.ErrorIs(t, shutdownErr, context.Canceled)
				}
			})
			t.Cleanup(func() {
				if shutdownErr := metricsProvider.Shutdown(canceledCtx); shutdownErr != nil {
					require.ErrorIs(t, shutdownErr, context.Canceled)
				}
			})
			t.Cleanup(func() {
				if shutdownErr := tracesProvider.Shutdown(canceledCtx); shutdownErr != nil {
					require.ErrorIs(t, shutdownErr, context.Canceled)
				}
			})
		})
	}
}

func writeTestOTLPTLSFiles(t *testing.T) (string, string, string) {
	t.Helper()

	now := time.Now().UTC()
	maxSerial := new(big.Int).Lsh(big.NewInt(1), 128)
	caSerial, err := crand.Int(crand.Reader, maxSerial)
	require.NoError(t, err)
	caSerial.Add(caSerial, big.NewInt(1))

	clientSerial, err := crand.Int(crand.Reader, maxSerial)
	require.NoError(t, err)
	clientSerial.Add(clientSerial, big.NewInt(1))

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	require.NoError(t, err)

	caTemplate := &x509.Certificate{
		SerialNumber:          caSerial,
		Subject:               pkix.Name{CommonName: "telemetry test CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caCertificateDER, err := x509.CreateCertificate(crand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	require.NoError(t, err)

	clientKey, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	require.NoError(t, err)

	clientTemplate := &x509.Certificate{
		SerialNumber: clientSerial,
		Subject:      pkix.Name{CommonName: "telemetry test client"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	clientCertificateDER, err := x509.CreateCertificate(crand.Reader, clientTemplate, caTemplate, &clientKey.PublicKey, caKey)
	require.NoError(t, err)

	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(clientKey)
	require.NoError(t, err)

	directory := t.TempDir()
	certFile := filepath.Join(directory, "client.crt")
	keyFile := filepath.Join(directory, "client.key")
	caFile := filepath.Join(directory, "ca.crt")

	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: cryptoutilSharedMagic.StringPEMTypeCertificate, Bytes: clientCertificateDER}), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: cryptoutilSharedMagic.StringPEMTypePKCS8PrivateKey, Bytes: privateKeyDER}), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: cryptoutilSharedMagic.StringPEMTypeCertificate, Bytes: caCertificateDER}), cryptoutilSharedMagic.CacheFilePermissions))

	return certFile, keyFile, caFile
}
