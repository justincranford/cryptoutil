// Copyright (c) 2025-2026 Justin Cranford.

package barrier_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"testing"

	joseJwk "github.com/lestrrat-go/jwx/v3/jwk"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilUnsealKeysService "cryptoutil/internal/apps-framework/service/server/barrier/unsealkeysservice"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilSharedCryptoJose "cryptoutil/internal/shared/crypto/jose"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
	cryptoutilSharedTelemetry "cryptoutil/internal/shared/telemetry"
)

func newBarrierTestTelemetryService(t *testing.T) (*cryptoutilSharedTelemetry.TelemetryService, error) {
	t.Helper()

	ctx := context.Background()
	settings := cryptoutilAppsFrameworkServiceConfig.NewTestConfig(cryptoutilSharedMagic.IPv4Loopback, 0, true).ToTelemetrySettings()

	service, err := cryptoutilSharedTelemetry.NewTelemetryService(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("failed to create barrier test telemetry: %w", err)
	}

	t.Cleanup(func() { service.Shutdown() })

	return service, nil
}

func newBarrierTestJWKGenService(t *testing.T, telemetryService *cryptoutilSharedTelemetry.TelemetryService) (*cryptoutilSharedCryptoJose.JWKGenService, error) {
	t.Helper()

	service, err := cryptoutilAppsFrameworkServiceServerBarrier.ExportedNewBarrierTestJWKGenService(context.Background(), telemetryService)
	if err != nil {
		return nil, err
	}

	t.Cleanup(func() { cryptoutilAppsFrameworkServiceServerBarrier.ExportedShutdownBarrierTestJWKGenService(service) })

	return service, nil
}

func newBarrierTestJWKGenServiceWithTelemetry(t *testing.T) (*cryptoutilSharedCryptoJose.JWKGenService, error) {
	t.Helper()

	telemetryService, err := newBarrierTestTelemetryService(t)
	if err != nil {
		return nil, err
	}

	return newBarrierTestJWKGenService(t, telemetryService)
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	// Setup: Create shared heavyweight resources ONCE.
	var (
		dbCleanup func() error
		err       error
	)

	testDB, dbCleanup, err = cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic("TestMain: failed to create shared SQLite test database: " + err.Error())
	}

	testSQLDB, err = testDB.DB()
	if err != nil {
		if cleanupErr := dbCleanup(); cleanupErr != nil {
			log.Printf("failed to close barrier test database after setup failure: %v", cleanupErr)
		}

		panic("TestMain: failed to get shared SQL DB: " + err.Error())
	}

	// Create barrier tables.
	if err := createBarrierTables(testSQLDB); err != nil {
		panic("TestMain: failed to create tables: " + err.Error())
	}

	// Initialize telemetry.
	testTelemetryService, err = cryptoutilSharedTelemetry.NewTelemetryService(ctx, cryptoutilAppsFrameworkServiceConfig.NewTestConfig(cryptoutilSharedMagic.IPv4Loopback, 0, true).ToTelemetrySettings())
	if err != nil {
		panic("TestMain: failed to create telemetry: " + err.Error())
	}
	defer testTelemetryService.Shutdown()

	// Initialize JWK gen service.
	testJWKGenService, err = cryptoutilAppsFrameworkServiceServerBarrier.ExportedNewBarrierTestJWKGenService(ctx, testTelemetryService)
	if err != nil {
		panic("TestMain: failed to create JWK gen service: " + err.Error())
	}
	defer cryptoutilAppsFrameworkServiceServerBarrier.ExportedShutdownBarrierTestJWKGenService(testJWKGenService)

	// Generate unseal JWK for testing.
	_, unsealJWK, _, _, _, err := testJWKGenService.GenerateJWEJWK(&cryptoutilSharedCryptoJose.EncA256GCM, &cryptoutilSharedCryptoJose.AlgA256KW)
	if err != nil {
		panic("TestMain: failed to generate unseal JWK: " + err.Error())
	}

	testUnsealService, err = cryptoutilUnsealKeysService.NewUnsealKeysServiceSimple([]joseJwk.Key{unsealJWK})
	if err != nil {
		panic("TestMain: failed to create unseal service: " + err.Error())
	}

	cryptoutilAppsFrameworkServiceServerBarrier.ExportedSetBarrierTestResources(testDB, testTelemetryService, testJWKGenService, testUnsealService)

	// Create barrier repository.
	barrierRepo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(testDB)
	if err != nil {
		panic("TestMain: failed to create barrier repository: " + err.Error())
	}
	defer barrierRepo.Shutdown()

	// Create barrier service.
	testService, err = cryptoutilAppsFrameworkServiceServerBarrier.NewService(
		ctx,
		testTelemetryService,
		testJWKGenService,
		barrierRepo,
		testUnsealService,
	)
	if err != nil {
		panic("TestMain: failed to create barrier service: " + err.Error())
	}

	defer testService.Shutdown()

	// Run all tests and release shared resources before os.Exit skips defers.
	exitCode := m.Run()

	testService.Shutdown()
	barrierRepo.Shutdown()
	testUnsealService.Shutdown()
	cryptoutilAppsFrameworkServiceServerBarrier.ExportedShutdownBarrierTestJWKGenService(testJWKGenService)
	testTelemetryService.Shutdown()

	if closeErr := dbCleanup(); closeErr != nil {
		fmt.Fprintf(os.Stderr, "TestMain: failed to close shared SQLite test DB: %v\n", closeErr)
		exitCode = 1
	}

	os.Exit(exitCode)
}
