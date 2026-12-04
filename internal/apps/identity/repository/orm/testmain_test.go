// Copyright (c) 2025-2026 Justin Cranford.
//

package orm

import (
	"log"
	"os"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var sharedTestDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared identity ORM test database: %v", err)
	}

	db.Logger = logger.Default.LogMode(logger.Silent)

	err = db.AutoMigrate(
		&cryptoutilIdentityDomain.User{},
		&cryptoutilIdentityDomain.Client{},
		&cryptoutilIdentityDomain.Token{},
		&cryptoutilIdentityDomain.Key{},
		&WebAuthnCredential{},
		&cryptoutilIdentityDomain.AuthFlow{},
		&cryptoutilIdentityDomain.AuthProfile{},
		&cryptoutilIdentityDomain.AuthorizationRequest{},
		&cryptoutilIdentityDomain.Session{},
		&cryptoutilIdentityDomain.ClientProfile{},
		&cryptoutilIdentityDomain.ConsentDecision{},
		&cryptoutilIdentityDomain.MFAFactor{},
		&cryptoutilIdentityDomain.ClientSecretVersion{},
		&cryptoutilIdentityDomain.ClientSecretHistory{},
		&cryptoutilIdentityDomain.KeyRotationEvent{},
		&cryptoutilIdentityDomain.DeviceAuthorization{},
		&cryptoutilIdentityDomain.EmailOTP{},
		&cryptoutilIdentityDomain.PushedAuthorizationRequest{},
		&cryptoutilIdentityDomain.RecoveryCode{},
	)
	if err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close identity ORM test database after migration failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared identity ORM test database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close identity ORM test database after setup failure: %v", cleanupErr)
		}

		log.Fatalf("failed to get shared identity ORM SQL database: %v", err)
	}

	sqlDB.SetMaxOpenConns(cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
	sqlDB.SetMaxIdleConns(cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
	sqlDB.SetConnMaxLifetime(0)
	sqlDB.SetConnMaxIdleTime(0)

	sharedTestDB = db

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared identity ORM test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
