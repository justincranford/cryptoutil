package server

import (
	"log"
	"os"
	"sync"
	"testing"

	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilCAStorage "cryptoutil/internal/apps/sm-kms/server/pki/storage"

	"gorm.io/gorm"
)

var (
	testDB      *gorm.DB
	testDBMutex sync.Mutex
)

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	if err := db.AutoMigrate(
		&cryptoutilCAStorage.StoredCertificate{},
		&cryptoutilCAStorage.StoredAuthority{},
		&cryptoutilCAStorage.StoredCRLSequence{},
		&cryptoutilAppsFrameworkServiceServerBarrier.RootKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.ContentKey{},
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

func lockAndResetPKITestDB(t *testing.T) *gorm.DB {
	t.Helper()

	testDBMutex.Lock()
	if err := testDB.Exec("DELETE FROM " + (cryptoutilCAStorage.StoredCertificate{}).TableName()).Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	if err := testDB.Exec("DELETE FROM " + (cryptoutilCAStorage.StoredCRLSequence{}).TableName()).Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	if err := testDB.Exec("DELETE FROM " + (cryptoutilCAStorage.StoredAuthority{}).TableName()).Error; err != nil {
		testDBMutex.Unlock()
		t.Fatal(err)
	}

	return testDB
}

func unlockPKITestDB() {
	testDBMutex.Unlock()
}
