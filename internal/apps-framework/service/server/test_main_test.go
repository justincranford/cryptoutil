// Copyright (c) 2025-2026 Justin Cranford.
package server

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkServiceConfigTlsGenerator "cryptoutil/internal/apps-framework/service/config/tls_generator"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilAppsFrameworkServiceTestHelpTLS "cryptoutil/internal/apps-framework/service/test_help_tls"

	"gorm.io/gorm"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	var (
		cleanup func() error
		err     error
	)

	testDB, cleanup, err = cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic("failed to create shared server test database: " + err.Error())
	}

	publicTLSSettings := cryptoutilAppsFrameworkServiceTestHelpTLS.NewTestTLSSettingsForTestMain()

	publicTLSMaterial, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(publicTLSSettings)
	if err != nil {
		panic("failed to create shared public TLS material: " + err.Error())
	}

	privateTLSSettings := cryptoutilAppsFrameworkServiceTestHelpTLS.NewTestTLSSettingsForTestMain()

	privateTLSMaterial, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(privateTLSSettings)
	if err != nil {
		panic("failed to create shared private TLS material: " + err.Error())
	}

	cryptoutilAppsFrameworkServiceTestHelpTLS.ConfigureSharedTestTLSMaterials(publicTLSMaterial, privateTLSMaterial)

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared server test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
