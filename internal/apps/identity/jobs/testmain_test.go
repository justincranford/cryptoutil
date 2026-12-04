package jobs

import (
	"log"
	"os"
	"sync"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	testDB      *gorm.DB
	testDBMutex sync.Mutex
)

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	db.Logger = logger.Default.LogMode(logger.Silent)
	if err := db.AutoMigrate(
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

func lockAndResetTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	testDBMutex.Lock()
	if err := testDB.Exec("DELETE FROM client_secret_versions").Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	if err := testDB.Exec("DELETE FROM key_rotation_events").Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	if err := testDB.Exec("DELETE FROM tokens").Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	if err := testDB.Exec("DELETE FROM clients").Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	return testDB
}

func unlockTestDB() {
	testDBMutex.Unlock()
}
