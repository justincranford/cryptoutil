package mfa_test

import (
	"log"
	"os"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilIdentityMfa "cryptoutil/internal/apps/identity/mfa"
	cryptoutilIdentityMfaTestFixture "cryptoutil/internal/apps/identity/mfa/testfixture"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	db.Logger = logger.Default.LogMode(logger.Silent)
	if err := db.AutoMigrate(
		&cryptoutilIdentityDomain.RecoveryCode{},
		&cryptoutilIdentityMfa.WebAuthnCredential{},
		&cryptoutilIdentityMfa.WebAuthnSession{},
		&cryptoutilIdentityMfa.TOTPSecret{},
		&cryptoutilIdentityMfa.BackupCode{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close test database after migration failure: %v", cleanupErr)
		}

		panic(err)
	}

	testDB = db
	cryptoutilIdentityMfaTestFixture.DB = db

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
