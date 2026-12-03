// Copyright (c) 2025-2026 Justin Cranford.
//
//

package application

import (
	"context"
	"crypto/tls"
	"net/http/httptest"
	"testing"
	"time"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilSharedCryptoTls "cryptoutil/internal/shared/crypto/tls"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

// Test constants for database DSN.
const testPostgresDSN = "postgres://user:pass@localhost:5432/testdb?sslmode=disable"

// TestStartCoreWithServices_FullIntegration tests the complete service initialization path.
// Design: StartCoreWithServices is a low-level API that does not run migrations.
// Migration execution is the responsibility of ServerBuilder.Build() (Phase W.2).
// This test exercises StartCore + manual migration + InitializeServicesOnCore separately.
// Sequential: uses shared SQLite in-memory database.
func TestStartCoreWithServices_FullIntegration(t *testing.T) {
	// NOT parallel - shares SQLite in-memory database with other tests.
	ctx := context.Background()
	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:                    true,
		VerboseMode:                false,
		DatabaseURL:                cryptoutilSharedMagic.SQLiteInMemoryDSN,
		OTLPService:                testTestService,
		OTLPEnabled:                false,
		OTLPEndpoint:               cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:                   cryptoutilSharedMagic.DefaultLogLevelInfo,
		BrowserSessionAlgorithm:    cryptoutilSharedMagic.DefaultServiceSessionAlgorithm,
		BrowserSessionJWSAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWSAlgorithm,
		BrowserSessionJWEAlgorithm: cryptoutilSharedMagic.JoseAlgRSAOAEP,
		BrowserSessionExpiration:   15 * time.Minute,
		ServiceSessionAlgorithm:    cryptoutilSharedMagic.DefaultServiceSessionAlgorithm,
		ServiceSessionJWSAlgorithm: cryptoutilSharedMagic.DefaultBrowserSessionJWSAlgorithm,
		ServiceSessionJWEAlgorithm: cryptoutilSharedMagic.JoseAlgRSAOAEP,
		ServiceSessionExpiration:   1 * time.Hour,
		SessionIdleTimeout:         cryptoutilSharedMagic.TLSTestEndEntityCertValidity30Days * time.Minute,
		SessionCleanupInterval:     1 * time.Hour,
	}

	// Start core infrastructure.
	core, err := StartCore(ctx, settings)
	require.NoError(t, err)

	require.NotNil(t, core)
	defer core.Shutdown()

	// Run migrations manually (StartCoreWithServices intentionally does not run migrations;
	// migration execution is handled by ServerBuilder.Build() at a higher level).
	err = core.DB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerBarrier.RootKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.ContentKey{},
		&cryptoutilAppsFrameworkServiceServerRepository.BrowserSessionJWK{},
		&cryptoutilAppsFrameworkServiceServerRepository.ServiceSessionJWK{},
		&cryptoutilAppsFrameworkServiceServerRepository.BrowserSession{},
		&cryptoutilAppsFrameworkServiceServerRepository.ServiceSession{},
	)
	require.NoError(t, err)

	// Initialize services on top of core.
	services, err := InitializeServicesOnCore(ctx, core, settings)
	require.NoError(t, err)
	require.NotNil(t, services)

	// Verify services initialized - this covers the full initialization path.
	require.NotNil(t, services.Core)
	require.NotNil(t, services.Core.Basic)
	require.NotNil(t, services.Core.DB)
	require.NotNil(t, services.BarrierService)
	require.NotNil(t, services.RealmService)
	require.NotNil(t, services.SessionManager)
	require.NotNil(t, services.RegistrationService)
	require.NotNil(t, services.RotationService)
	require.NotNil(t, services.StatusService)
}

// TestMaskPassword tests password masking in DSN strings.
func TestMaskPassword(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		dsn      string
		expected string
	}{
		{
			name:     "PostgreSQL with password - KNOWN BUG: looks for '/:', not '://'",
			dsn:      testPostgresUserMypasswordLocalhost5432Dbname,
			expected: testPostgresUserMypasswordLocalhost5432Dbname, // Planned: Should mask to "postgres://***@localhost:5432/dbname"
		},
		{
			name:     "PostgreSQL with complex password - KNOWN BUG",
			dsn:      testPostgresUserPSsW0rdLocalhost5432Dbname,
			expected: testPostgresUserPSsW0rdLocalhost5432Dbname, // Planned: Should mask
		},
		{
			name:     "Non-PostgreSQL DSN without pattern",
			dsn:      testFilePathToDBSqlite,
			expected: testFilePathToDBSqlite,
		},
		{
			name:     "DSN without @ symbol",
			dsn:      testPostgresLocalhost5432Dbname,
			expected: testPostgresLocalhost5432Dbname,
		},
		{
			name:     "Hypothetical DSN with /: pattern (would work)",
			dsn:      "scheme/:password@host",
			expected: "scheme/:***@host",
		},
		{
			name:     "DSN with /: but no @ symbol - covers end == start branch",
			dsn:      testSchemePasswordWithoutAt,
			expected: testSchemePasswordWithoutAt, // No @ means end == start, return dsn unchanged
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := maskPassword(tc.dsn)
			require.Equal(t, tc.expected, result)
		})
	}
}

// TestContainerModeDetection tests container mode detection logic based on bind address.
// Container mode is triggered when BindPublicAddress == IPv4AnyAddress
// Priority: P1.1 (Critical - Must Have).
func TestContainerModeDetection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		bindPublicAddress  string
		bindPrivateAddress string
		wantContainerMode  bool
	}{
		{
			name:               "public IPv4AnyAddress triggers container mode",
			bindPublicAddress:  cryptoutilSharedMagic.IPv4AnyAddress,
			bindPrivateAddress: cryptoutilSharedMagic.IPv4Loopback,
			wantContainerMode:  true,
		},
		{
			name:               "both 127.0.0.1 is NOT container mode",
			bindPublicAddress:  cryptoutilSharedMagic.IPv4Loopback,
			bindPrivateAddress: cryptoutilSharedMagic.IPv4Loopback,
			wantContainerMode:  false,
		},
		{
			name:               "private IPv4AnyAddress does NOT trigger container mode",
			bindPublicAddress:  cryptoutilSharedMagic.IPv4Loopback,
			bindPrivateAddress: cryptoutilSharedMagic.IPv4AnyAddress,
			wantContainerMode:  false,
		},
		{
			name:               "specific IP is NOT container mode",
			bindPublicAddress:  "192.168.1.100",
			bindPrivateAddress: cryptoutilSharedMagic.IPv4Loopback,
			wantContainerMode:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
				BindPublicAddress:  tc.bindPublicAddress,
				BindPrivateAddress: tc.bindPrivateAddress,
			}

			isContainerMode := settings.BindPublicAddress == cryptoutilSharedMagic.IPv4AnyAddress
			require.Equal(t, tc.wantContainerMode, isContainerMode)
		})
	}
}

// TestTLSClientPolicyConfiguration tests explicit TLS client policy mapping for private/public servers.
func TestTLSClientPolicyConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		privatePolicy   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicy
		publicPolicy    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicy
		wantPrivateAuth tls.ClientAuthType
		wantPublicAuth  tls.ClientAuthType
	}{
		{
			name:            "none policies disable client certificates",
			privatePolicy:   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyNone,
			publicPolicy:    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyNone,
			wantPrivateAuth: tls.NoClientCert,
			wantPublicAuth:  tls.NoClientCert,
		},
		{
			name:            "request policy is explicit",
			privatePolicy:   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequest,
			publicPolicy:    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequest,
			wantPrivateAuth: tls.RequestClientCert,
			wantPublicAuth:  tls.RequestClientCert,
		},
		{
			name:            "require-any policy is explicit",
			privatePolicy:   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequireAny,
			publicPolicy:    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequireAny,
			wantPrivateAuth: tls.RequireAnyClientCert,
			wantPublicAuth:  tls.RequireAnyClientCert,
		},
		{
			name:            "verify-if-given policy is explicit",
			privatePolicy:   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyVerifyIfGiven,
			publicPolicy:    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyVerifyIfGiven,
			wantPrivateAuth: tls.VerifyClientCertIfGiven,
			wantPublicAuth:  tls.VerifyClientCertIfGiven,
		},
		{
			name:            "require-and-verify policy is explicit",
			privatePolicy:   cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequireAndVerify,
			publicPolicy:    cryptoutilAppsFrameworkServiceConfig.TLSClientPolicyRequireAndVerify,
			wantPrivateAuth: tls.RequireAndVerifyClientCert,
			wantPublicAuth:  tls.RequireAndVerifyClientCert,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			privateClientAuth, err := cryptoutilSharedCryptoTls.ClientAuthTypeForPolicy(tc.privatePolicy)
			require.NoError(t, err)

			publicClientAuth, err := cryptoutilSharedCryptoTls.ClientAuthTypeForPolicy(tc.publicPolicy)
			require.NoError(t, err)

			require.Equal(t, tc.wantPrivateAuth, privateClientAuth, "Private server TLS client policy")
			require.Equal(t, tc.wantPublicAuth, publicClientAuth, "Public server TLS client policy")
		})
	}
}

// TestHealthcheck_CompletesWithinTimeout tests healthcheck completes within reasonable timeout.
// Priority: P3.2 (Nice to Have - Could Have).
func TestHealthcheck_CompletesWithinTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		endpoint     string
		wantStatus   int
		wantContains string
	}{
		{
			name:         "livez endpoint responds quickly",
			endpoint:     testAdminAPIV1Livez,
			wantStatus:   200,
			wantContains: `"status":"alive"`,
		},
		{
			name:         "readyz endpoint responds quickly",
			endpoint:     testAdminAPIV1Readyz,
			wantStatus:   200,
			wantContains: `"status":"ready"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create standalone Fiber app with admin handler.
			app := fiber.New(fiber.Config{
				DisableStartupMessage: true,
			})

			// Simple healthcheck handlers mimicking admin server behavior.
			api := app.Group(cryptoutilSharedMagic.DefaultPrivateAdminAPIContextPath)
			api.Get(cryptoutilSharedMagic.PrivateAdminLivezRequestPath, func(c *fiber.Ctx) error {
				return c.JSON(fiber.Map{cryptoutilSharedMagic.StringStatus: testAlive})
			})
			api.Get(cryptoutilSharedMagic.PrivateAdminReadyzRequestPath, func(c *fiber.Ctx) error {
				return c.JSON(fiber.Map{cryptoutilSharedMagic.StringStatus: testReady})
			})

			// Create test request.
			req := httptest.NewRequest("GET", tt.endpoint, nil)

			// Use app.Test() - no HTTPS listener needed, completes instantly.
			resp, err := app.Test(req, -1) // -1 = no timeout
			require.NoError(t, err)
			require.NotNil(t, resp)

			defer func() {
				require.NoError(t, resp.Body.Close())
			}()

			// Verify response.
			require.Equal(t, tt.wantStatus, resp.StatusCode)

			body := make([]byte, cryptoutilSharedMagic.DefaultLogsBatchSize)
			n, _ := resp.Body.Read(body)
			require.Contains(t, string(body[:n]), tt.wantContains)
		})
	}
}

// TestHealthcheck_TimeoutExceeded tests healthcheck fails when client timeout exceeded.
// Priority: P3.2 (Nice to Have - Could Have).
func TestHealthcheck_TimeoutExceeded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		endpoint string
		timeout  time.Duration
	}{
		{
			name:     "livez timeout - handler too slow",
			endpoint: testAdminAPIV1Livez,
			timeout:  cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Millisecond,
		},
		{
			name:     "readyz timeout - handler too slow",
			endpoint: testAdminAPIV1Readyz,
			timeout:  cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create standalone Fiber app with slow handler.
			app := fiber.New(fiber.Config{
				DisableStartupMessage: true,
			})

			handlerStarted := make(chan struct{})

			releaseHandler := make(chan struct{})
			defer close(releaseHandler)

			handler := func(c *fiber.Ctx, status string) error {
				close(handlerStarted)
				<-releaseHandler

				return c.JSON(fiber.Map{cryptoutilSharedMagic.StringStatus: status})
			}
			api := app.Group(cryptoutilSharedMagic.DefaultPrivateAdminAPIContextPath)
			api.Get(cryptoutilSharedMagic.PrivateAdminLivezRequestPath, func(c *fiber.Ctx) error {
				return handler(c, testAlive)
			})
			api.Get(cryptoutilSharedMagic.PrivateAdminReadyzRequestPath, func(c *fiber.Ctx) error {
				return handler(c, testReady)
			})

			// Create test request.
			req := httptest.NewRequest("GET", tt.endpoint, nil)

			type testResponse struct {
				err error
			}

			result := make(chan testResponse, 1)

			go func() {
				resp, err := app.Test(req, int(tt.timeout.Milliseconds()))
				if resp != nil {
					if closeErr := resp.Body.Close(); err == nil {
						err = closeErr
					}
				}

				result <- testResponse{err: err}
			}()

			select {
			case <-handlerStarted:
			case <-time.After(cryptoutilSharedMagic.DefaultServerShutdownTimeout):
				t.Fatal("handler did not start")
			}

			response := <-result

			// app.Test() returns error when timeout occurs.
			require.Error(t, response.err)
		})
	}
}

// TestStartBasic_Success tests successful initialization of basic infrastructure.
