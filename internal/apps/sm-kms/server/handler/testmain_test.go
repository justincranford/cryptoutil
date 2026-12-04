// Copyright (c) 2025-2026 Justin Cranford.
package handler

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilAppsSmKmsModel "cryptoutil/internal/apps/sm-kms/server/model"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	db.Logger = logger.Default.LogMode(logger.Silent)
	if err := db.AutoMigrate(
		&cryptoutilAppsSmKmsModel.Message{},
		&cryptoutilAppsSmKmsModel.MessageRecipientJWK{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close test database after migration failure: %v", cleanupErr)
		}

		panic(err)
	}

	testDB = db

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
