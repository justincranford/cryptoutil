// Copyright (c) 2025-2026 Justin Cranford.
package testutil

import (
	"crypto/x509"
	"fmt"
	"io"
	http "net/http"
	"net/http/httptest"
	"sync"
	"testing"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceConfigTlsGenerator "cryptoutil/internal/apps-framework/service/config/tls_generator"

	cryptoutilAppsFrameworkServiceTestHelpTLS "cryptoutil/internal/apps-framework/service/test_help_tls"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

var (
	serverSettings    *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings
	publicTLS         *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings
	privateTLS        *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings
	publicRootCAPool  *x509.CertPool
	privateRootCAPool *x509.CertPool
	fixturesMutex     sync.Mutex
	fixturesReady     bool
)

// ConfigureTestFixtures installs the shared server test fixtures used by this package.
func ConfigureTestFixtures(
	settings *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings,
	publicTLSSettings *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings,
	privateTLSSettings *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings,
	publicMaterial *cryptoutilAppsFrameworkServiceConfig.TLSMaterial,
	privateMaterial *cryptoutilAppsFrameworkServiceConfig.TLSMaterial,
) {
	fixturesMutex.Lock()
	defer fixturesMutex.Unlock()

	serverSettings = settings
	publicTLS = publicTLSSettings
	privateTLS = privateTLSSettings
	publicRootCAPool = publicMaterial.RootCAPool
	privateRootCAPool = privateMaterial.RootCAPool
	cryptoutilAppsFrameworkServiceTestHelpTLS.ConfigureSharedTestTLSMaterials(publicMaterial, privateMaterial)

	fixturesReady = true
}

// Initialize is called from TestMain to setup shared test fixtures.
func Initialize() error {
	fixturesMutex.Lock()
	defer fixturesMutex.Unlock()

	if fixturesReady {
		return nil
	}

	// Create shared ServiceFrameworkServerSettings fixture for tests (port 0 for dynamic allocation).
	serverSettings = &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		BindPublicProtocol:          cryptoutilSharedMagic.ProtocolHTTPS,
		BindPublicAddress:           cryptoutilSharedMagic.IPv4Loopback,
		BindPublicPort:              0,
		BindPrivateProtocol:         cryptoutilSharedMagic.ProtocolHTTPS,
		BindPrivateAddress:          cryptoutilSharedMagic.IPv4Loopback,
		BindPrivatePort:             0,
		PublicBrowserAPIContextPath: cryptoutilSharedMagic.PathPrefixBrowser,
		PublicServiceAPIContextPath: cryptoutilSharedMagic.PathPrefixService,
		PrivateAdminAPIContextPath:  "/admin",
		TLSPublicDNSNames:           []string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault},
		TLSPublicIPAddresses:        []string{cryptoutilSharedMagic.IPv4Loopback},
		TLSPrivateDNSNames:          []string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault},
		TLSPrivateIPAddresses:       []string{cryptoutilSharedMagic.IPv4Loopback},
		TLSPublicProvisionMode:      cryptoutilAppsFrameworkServiceConfig.TLSProvisionModeAuto,
		TLSPrivateProvisionMode:     cryptoutilAppsFrameworkServiceConfig.TLSProvisionModeAuto,
	}

	// Generate shared TLS fixtures for tests (auto-mode, localhost/IPs).
	var err error

	publicTLS, err = cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateAutoTLSGeneratedSettings([]string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault}, []string{cryptoutilSharedMagic.IPv4Loopback}, cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year)
	if err != nil {
		return fmt.Errorf("failed to generate public TLS settings: %w", err)
	}

	privateTLS, err = cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateAutoTLSGeneratedSettings([]string{cryptoutilSharedMagic.DefaultOTLPHostnameDefault}, []string{cryptoutilSharedMagic.IPv4Loopback}, cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year)
	if err != nil {
		return fmt.Errorf("failed to generate private TLS settings: %w", err)
	}

	// Build root CA pools for use in test HTTP clients (avoids InsecureSkipVerify).
	publicMat, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(publicTLS)
	if err != nil {
		return fmt.Errorf("failed to generate public TLS material: %w", err)
	}

	publicRootCAPool = publicMat.RootCAPool

	privateMat, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(privateTLS)
	if err != nil {
		return fmt.Errorf("failed to generate private TLS material: %w", err)
	}

	privateRootCAPool = privateMat.RootCAPool
	cryptoutilAppsFrameworkServiceTestHelpTLS.ConfigureSharedTestTLSMaterials(publicMat, privateMat)

	fixturesReady = true

	return nil
}

func ensureTestFixtures() {
	if err := Initialize(); err != nil {
		panic(fmt.Sprintf("testutil: failed to initialize shared server fixtures: %v", err))
	}
}

// ServiceFrameworkServerSettings returns a *copy* of the test ServiceFrameworkServerSettings fixture.
// Returns a copy to prevent race conditions when parallel tests modify settings.
func ServiceFrameworkServerSettings() *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings {
	ensureTestFixtures()

	// Deep copy to prevent race conditions when tests modify settings.
	settingsCopy := *serverSettings

	// Deep copy slices to prevent shared slice modifications.
	settingsCopy.TLSPublicDNSNames = make([]string, len(serverSettings.TLSPublicDNSNames))
	settingsCopy.TLSPublicIPAddresses = make([]string, len(serverSettings.TLSPublicIPAddresses))
	settingsCopy.TLSPrivateDNSNames = make([]string, len(serverSettings.TLSPrivateDNSNames))
	settingsCopy.TLSPrivateIPAddresses = make([]string, len(serverSettings.TLSPrivateIPAddresses))

	copy(settingsCopy.TLSPublicDNSNames, serverSettings.TLSPublicDNSNames)
	copy(settingsCopy.TLSPublicIPAddresses, serverSettings.TLSPublicIPAddresses)
	copy(settingsCopy.TLSPrivateDNSNames, serverSettings.TLSPrivateDNSNames)
	copy(settingsCopy.TLSPrivateIPAddresses, serverSettings.TLSPrivateIPAddresses)

	return &settingsCopy
}

// PublicTLS returns the shared test public TLS fixture.
func PublicTLS() *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings {
	ensureTestFixtures()

	return publicTLS
}

// PrivateTLS returns the shared test private TLS fixture.
func PrivateTLS() *cryptoutilAppsFrameworkServiceConfigTlsGenerator.TLSGeneratedSettings {
	ensureTestFixtures()

	return privateTLS
}

// PublicRootCAPool returns the root CA pool for the shared public TLS fixture.
// Use this in test HTTP clients instead of InsecureSkipVerify.
func PublicRootCAPool() *x509.CertPool {
	ensureTestFixtures()

	return publicRootCAPool
}

// PrivateRootCAPool returns the root CA pool for the shared private TLS fixture.
// Use this in test HTTP clients instead of InsecureSkipVerify.
func PrivateRootCAPool() *x509.CertPool {
	ensureTestFixtures()

	return privateRootCAPool
}

// AssertOpenAPISpecHandler validates that a Fiber handler correctly serves an OpenAPI JSON spec.
// Tests: HTTP 200 response, application/json content type, required openapi/info/paths fields.
func AssertOpenAPISpecHandler(t *testing.T, handler fiber.Handler) {
	t.Helper()

	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/spec", handler)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/spec", nil)
	resp, err := app.Test(req, -1)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	require.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NotEmpty(t, body)

	bodyStr := string(body)
	require.Contains(t, bodyStr, `"openapi"`)
	require.Contains(t, bodyStr, `"info"`)
	require.Contains(t, bodyStr, `"paths"`)
}
