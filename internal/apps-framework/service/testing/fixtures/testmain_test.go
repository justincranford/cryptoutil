// Copyright (c) 2025-2026 Justin Cranford.

package fixtures_test

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"

	"gorm.io/gorm"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared fixtures test database: %v", err)
	}

	testDB = db

	if err = testDB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerRepository.Tenant{},
		&cryptoutilAppsFrameworkServiceServerRepository.TenantRealm{},
		&cryptoutilAppsFrameworkServiceServerRepository.User{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close fixtures test database after migration failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared fixtures test database: %v", err)
	}

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared fixtures test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
