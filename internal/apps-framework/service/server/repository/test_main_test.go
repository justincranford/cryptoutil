// Copyright (c) 2025-2026 Justin Cranford.
package repository

import (
	"log"
	"os"
	"testing"

	cryptoutilAppsFrameworkServiceServerDomain "cryptoutil/internal/apps-framework/service/server/domain"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var sharedTestDB *gorm.DB

func newRepositoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDB(t)
	if err := db.AutoMigrate(
		&Tenant{},
		&User{},
		&Client{},
		&Role{},
		&UserRole{},
		&ClientRole{},
		&TenantRealm{},
		&UnverifiedUser{},
		&UnverifiedClient{},
		&cryptoutilAppsFrameworkServiceServerDomain.TenantJoinRequest{},
	); err != nil {
		require.FailNowf(t, cryptoutilSharedMagic.CICDTestFatalfFailureMessage, "failed to migrate repository test database: %v", err)
	}

	return db
}

func TestMain(m *testing.M) {
	var (
		dbCleanup func() error
		err       error
	)

	sharedTestDB, dbCleanup, err = cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic("failed to create shared repository test database: " + err.Error())
	}

	if err = sharedTestDB.AutoMigrate(
		&Tenant{},
		&User{},
		&Client{},
		&Role{},
		&UserRole{},
		&ClientRole{},
		&TenantRealm{},
		&UnverifiedUser{},
		&UnverifiedClient{},
		&cryptoutilAppsFrameworkServiceServerDomain.TenantJoinRequest{},
	); err != nil {
		if cleanupErr := dbCleanup(); cleanupErr != nil {
			log.Printf("failed to close repository test database after migration failure: %v", cleanupErr)
		}

		panic("failed to migrate shared repository test database: " + err.Error())
	}

	contextMigrationCleanup, err := InitContextMigrationFixture()
	if err != nil {
		if cleanupErr := dbCleanup(); cleanupErr != nil {
			log.Printf("failed to close repository test database after fixture failure: %v", cleanupErr)
		}

		panic(err)
	}

	exitCode := m.Run()

	if cleanupErr := contextMigrationCleanup(); cleanupErr != nil {
		log.Printf("failed to close context migration fixture: %v", cleanupErr)

		exitCode = 1
	}

	if cleanupErr := dbCleanup(); cleanupErr != nil {
		log.Printf("failed to close shared repository test database: %v", cleanupErr)
		exitCode = 1
	}

	os.Exit(exitCode)
}
