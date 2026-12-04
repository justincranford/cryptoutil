package apis

import (
	"log"
	"os"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"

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
		&cryptoutilIdentityDomain.User{},
		&cryptoutilIdentityDomain.Client{},
		&cryptoutilIdentityDomain.ClientSecretVersion{},
		&cryptoutilIdentityDomain.KeyRotationEvent{},
		&cryptoutilIdentityDomain.Token{},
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
