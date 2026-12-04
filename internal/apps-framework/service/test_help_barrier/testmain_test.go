// Copyright (c) 2025-2026 Justin Cranford.

package test_help_barrier

import (
	"log"
	"os"
	"sync"
	"testing"

	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var (
	testDB      *gorm.DB
	testDBMutex sync.Mutex
)

func TestMain(m *testing.M) {
	var (
		cleanup func() error
		err     error
	)

	testDB, cleanup, err = cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared barrier-helper test database: %v", err)
	}

	if err = testDB.AutoMigrate(
		&cryptoutilAppsFrameworkServiceServerBarrier.RootKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey{},
		&cryptoutilAppsFrameworkServiceServerBarrier.ContentKey{},
	); err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			log.Printf("failed to close barrier-helper database after migration failure: %v", cleanupErr)
		}

		log.Fatalf("failed to migrate shared barrier-helper test database: %v", err)
	}

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared barrier-helper test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}

func lockAndResetTestDB(t *testing.T) func() {
	t.Helper()
	testDBMutex.Lock()

	if err := testDB.Exec("DELETE FROM barrier_content_keys").Error; err != nil {
		testDBMutex.Unlock()
		require.FailNowf(t, cryptoutilSharedMagic.CICDTestFatalfFailureMessage, "failed to reset shared content keys: %v", err)
	}

	if err := testDB.Exec("DELETE FROM barrier_intermediate_keys").Error; err != nil {
		testDBMutex.Unlock()
		require.FailNowf(t, cryptoutilSharedMagic.CICDTestFatalfFailureMessage, "failed to reset shared intermediate keys: %v", err)
	}

	if err := testDB.Exec("DELETE FROM barrier_root_keys").Error; err != nil {
		testDBMutex.Unlock()
		require.FailNowf(t, cryptoutilSharedMagic.CICDTestFatalfFailureMessage, "failed to reset shared root keys: %v", err)
	}

	return testDBMutex.Unlock
}
