// Copyright (c) 2025-2026 Justin Cranford.

package realm

import (
	"context"
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	var (
		cleanup func() error
		err     error
	)

	testDB, cleanup, err = cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared realm test database: %v", err)
	}

	testDB.Logger = logger.Default.LogMode(logger.Silent)

	repo, err := NewDBRealmRepository(testDB, nil)
	if err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close realm test database after repository setup failure: %v", cleanupErr)
		}

		log.Fatalf("failed to create shared DB realm repository: %v", err)
	}

	if err = repo.Migrate(context.Background()); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close realm test database after migration failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared realm test database: %v", err)
	}

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared realm test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
