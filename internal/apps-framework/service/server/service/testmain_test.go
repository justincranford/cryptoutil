// Copyright (c) 2025-2026 Justin Cranford.

package service

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"

	"gorm.io/gorm"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared service test database: %v", err)
	}

	testDB = db

	if err = testDB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerRepository.Tenant{},
		&cryptoutilAppsFrameworkServiceServerRepository.TenantRealm{},
		&cryptoutilAppsFrameworkServiceServerRepository.User{},
		&cryptoutilAppsFrameworkServiceServerRepository.Client{},
		&cryptoutilAppsFrameworkServiceServerRepository.UnverifiedUser{},
		&cryptoutilAppsFrameworkServiceServerRepository.UnverifiedClient{},
		&cryptoutilAppsFrameworkServiceServerRepository.Role{},
		&cryptoutilAppsFrameworkServiceServerRepository.UserRole{},
		&cryptoutilAppsFrameworkServiceServerRepository.ClientRole{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close service test database after migration failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared service test database: %v", err)
	}

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared service test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
