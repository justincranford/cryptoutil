// Copyright (c) 2025-2026 Justin Cranford.
//
//

package config

import (
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const testInvalidOTLPCollectorLifecycleEndpointErr = "invalid OTLP Collector lifecycle endpoint"

// validBaseSettings returns a valid base configuration for testing.
// Test cases override specific fields to test validation.
func validBaseSettings() *ServiceFrameworkServerSettings {
	return &ServiceFrameworkServerSettings{
		DevMode:             false,
		BindPublicAddress:   cryptoutilSharedMagic.IPv4Loopback,
		BindPublicPort:      cryptoutilSharedMagic.TestServerPort,
		BindPrivateAddress:  cryptoutilSharedMagic.IPv4Loopback,
		BindPrivatePort:     cryptoutilSharedMagic.TestAdminPort,
		BindPublicProtocol:  cryptoutilSharedMagic.ProtocolHTTPS,
		BindPrivateProtocol: cryptoutilSharedMagic.ProtocolHTTPS,
		LogLevel:            cryptoutilSharedMagic.DefaultLogLevelInfo,
		DatabaseURL:         "sqlite://file::memory:",
		TLSPublicDNSNames:   []string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault},
		TLSPrivateDNSNames:  []string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault},
		BrowserIPRateLimit:  cryptoutilSharedMagic.JoseJAMaxMaterials,
		ServiceIPRateLimit:  cryptoutilSharedMagic.JoseJAMaxMaterials,
		OTLPEndpoint:        "http://localhost:4317",
	}
}

// TestValidateConfiguration tests all configuration validation scenarios.
func TestValidateConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		modify           func(*ServiceFrameworkServerSettings)
		wantErrorMessage string
	}{
		// Address validation (dev mode).
		{
			name: "reject 0.0.0.0 public address in dev mode",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.DevMode = true
				s.BindPublicAddress = cryptoutilSharedMagic.IPv4AnyAddress
			},
			wantErrorMessage: "CRITICAL: bind public address cannot be 0.0.0.0 in test/dev mode",
		},
		{
			name: "reject 0.0.0.0 private address in dev mode",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.DevMode = true
				s.BindPrivateAddress = cryptoutilSharedMagic.IPv4AnyAddress
			},
			wantErrorMessage: "CRITICAL: bind private address cannot be 0.0.0.0 in test/dev mode",
		},
		{
			name: "allow 0.0.0.0 public address in prod mode (containers)",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicAddress = cryptoutilSharedMagic.IPv4AnyAddress
			},
			wantErrorMessage: "",
		},
		{
			name: "blank public address",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicAddress = ""
			},
			wantErrorMessage: testBindPublicAddressCannotBeBlank,
		},
		{
			name: "blank private address",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPrivateAddress = ""
			},
			wantErrorMessage: testBindPrivateAddressCannotBeBlank,
		},
		// Valid production configurations.
		{
			name: "valid production PostgreSQL config",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicAddress = test1921681100
				s.BindPublicPort = cryptoutilSharedMagic.TestServerPort
				s.DatabaseURL = "postgres://user:pass@db.example.com:5432/production"
				s.TLSPublicDNSNames = []string{"api.example.com"}
				s.OTLPEndpoint = "http://otel-collector:4317"
			},
			wantErrorMessage: "",
		},
		// Config format validation.
		{
			name: "invalid database URL format (missing ://)",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.DatabaseURL = "invalid-format-no-scheme"
			},
			wantErrorMessage: testInvalidDatabaseURLFormat,
		},
		{
			name: testInvalidLogLevel,
			modify: func(s *ServiceFrameworkServerSettings) {
				s.LogLevel = "INVALID_LEVEL"
			},
			wantErrorMessage: "invalid log level 'INVALID_LEVEL'",
		},
		{
			name: "invalid CORS origin format (missing scheme)",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.CORSAllowedOrigins = []string{"invalid-origin-no-scheme"}
			},
			wantErrorMessage: testInvalidCorsOriginFormat,
		},
		{
			name: "invalid OTLP endpoint format (missing scheme)",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.OTLPEnabled = true
				s.OTLPEndpoint = "invalid-endpoint-no-scheme"
			},
			wantErrorMessage: testInvalidOtlpEndpointFormat,
		},
		{
			name: "OTLP enabled requires explicit collector lifecycle endpoint",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.OTLPEnabled = true
				s.OTLPHealthEndpoint = ""
			},
			wantErrorMessage: "OTLP Collector lifecycle endpoint is required",
		},
		{
			name: "OTLP collector lifecycle URL rejects query strings",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.OTLPEnabled = true
				s.OTLPHealthEndpoint = testOTLPHealthEndpoint + "?"
				s.OTLPTLSCAFile = testOTLPTLSCAFile
				s.OTLPTLSCertFile = testOTLPTLSCertFile
				s.OTLPTLSKeyFile = testOTLPTLSKeyFile
			},
			wantErrorMessage: testInvalidOTLPCollectorLifecycleEndpointErr,
		},
		{
			name: "OTLP collector lifecycle URL rejects root path",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.OTLPEnabled = true
				s.OTLPHealthEndpoint = "https://otel-health:13133/"
				s.OTLPTLSCAFile = testOTLPTLSCAFile
				s.OTLPTLSCertFile = testOTLPTLSCertFile
				s.OTLPTLSKeyFile = testOTLPTLSKeyFile
			},
			wantErrorMessage: testInvalidOTLPCollectorLifecycleEndpointErr,
		},
		// Port edge cases.
		{
			name: "both ports 0 is valid (dynamic allocation)",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicPort = 0
				s.BindPrivatePort = 0
			},
			wantErrorMessage: "",
		},
		{
			name: "same non-zero ports rejected",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicPort = cryptoutilSharedMagic.TestServerPort
				s.BindPrivatePort = cryptoutilSharedMagic.TestServerPort
			},
			wantErrorMessage: "public port (8080) and private port (8080) cannot be the same",
		},
		{
			name: "public port 0 with non-zero private port is valid",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicPort = 0
				s.BindPrivatePort = cryptoutilSharedMagic.TestAdminPort
			},
			wantErrorMessage: "",
		},
		// Protocol validation.
		{
			name: testInvalidPublicProtocol,
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicProtocol = testFtp
			},
			wantErrorMessage: testInvalidPublicProtocolFtp,
		},
		{
			name: testInvalidPrivateProtocol,
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPrivateProtocol = "gopher"
			},
			wantErrorMessage: "invalid private protocol 'gopher'",
		},
		{
			name: "http protocol is valid",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicProtocol = cryptoutilSharedMagic.ProtocolHTTP
				s.BindPrivateProtocol = cryptoutilSharedMagic.ProtocolHTTP
			},
			wantErrorMessage: "",
		},
		// Rate limit validation.
		{
			name: "zero browser rate limit rejected",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BrowserIPRateLimit = 0
			},
			wantErrorMessage: testBrowserRateLimitCannotBe0,
		},
		{
			name: "zero service rate limit rejected",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.ServiceIPRateLimit = 0
			},
			wantErrorMessage: testServiceRateLimitCannotBe0,
		},
		{
			name: "very high browser rate limit warning",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BrowserIPRateLimit = 65000
			},
			wantErrorMessage: "browser rate limit 65000 is very high",
		},
		{
			name: "very high service rate limit warning",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.ServiceIPRateLimit = 65000
			},
			wantErrorMessage: "service rate limit 65000 is very high",
		},
		// HTTPS without TLS config.
		{
			name: "HTTPS public without TLS config",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicProtocol = cryptoutilSharedMagic.ProtocolHTTPS
				s.BindPrivateProtocol = cryptoutilSharedMagic.ProtocolHTTP
				s.TLSPublicDNSNames = nil
				s.TLSPublicIPAddresses = nil
			},
			wantErrorMessage: testHTTPSPublicProtocolRequiresTLSDNSNamesOrIPAddresses,
		},
		{
			name: "HTTPS private without TLS config",
			modify: func(s *ServiceFrameworkServerSettings) {
				s.BindPublicProtocol = cryptoutilSharedMagic.ProtocolHTTP
				s.BindPrivateProtocol = cryptoutilSharedMagic.ProtocolHTTPS
				s.TLSPrivateDNSNames = nil
				s.TLSPrivateIPAddresses = nil
			},
			wantErrorMessage: testHTTPSPrivateProtocolRequiresTLSDNSNamesOrIPAddresses,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := validBaseSettings()
			tc.modify(s)
			err := validateConfiguration(s)

			if tc.wantErrorMessage != "" {
				require.Error(t, err, "Test case %s should fail", tc.name)
				require.Contains(t, err.Error(), tc.wantErrorMessage)
			} else {
				require.NoError(t, err, "Test case %s should pass", tc.name)
			}
		})
	}
}

// TestNewTestConfig tests that NewTestConfig helper works correctly.
func TestNewTestConfig(t *testing.T) {
	t.Parallel()

	s := NewTestConfig(cryptoutilSharedMagic.IPv4Loopback, 0, true)
	require.NotNil(t, s)
	require.Equal(t, cryptoutilSharedMagic.IPv4Loopback, s.BindPublicAddress)
}
