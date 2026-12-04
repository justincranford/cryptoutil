// Copyright (c) 2025-2026 Justin Cranford.

package builder

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"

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
		log.Fatalf("failed to create shared builder test database: %v", err)
	}

	if err = testDB.Exec("CREATE TABLE barrier_root_keys (uuid TEXT PRIMARY KEY)").Error; err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close builder test database after schema setup failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared builder test database: %v", err)
	}

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared builder test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
