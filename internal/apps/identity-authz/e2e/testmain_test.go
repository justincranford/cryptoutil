// Copyright (c) 2025-2026 Justin Cranford.
package e2e

import (
	"log"
	"os"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"

	"gorm.io/gorm"
)

var (
	testDB         *gorm.DB
	runE2ETestMain = func(m *testing.M) int { return m.Run() }
)

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	if err := db.AutoMigrate(
		&cryptoutilIdentityDomain.Client{},
		&cryptoutilIdentityDomain.ClientSecretVersion{},
		&cryptoutilIdentityDomain.KeyRotationEvent{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close test database after migration failure: %v", cleanupErr)
		}

		panic(err)
	}

	testDB = db

	exitCode := runE2ETestMain(m)

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
