package storage

import (
	"log"
	"os"
	"sync"
	"testing"

	cryptoutilAppsFrameworkTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"

	"gorm.io/gorm"
)

var (
	testDB               *gorm.DB
	authorityTestDBMutex sync.Mutex
)

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilAppsFrameworkTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	if err := db.AutoMigrate(&StoredCertificate{}, &StoredAuthority{}, &StoredCRLSequence{}); err != nil {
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

func lockAndResetAuthorityTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	authorityTestDBMutex.Lock()
	if err := testDB.Exec("DELETE FROM " + (StoredAuthority{}).TableName()).Error; err != nil {
		authorityTestDBMutex.Unlock()
		t.Fatal(err)
	}

	return testDB
}

func unlockAuthorityTestDB() {
	authorityTestDBMutex.Unlock()
}
