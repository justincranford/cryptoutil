// Copyright (c) 2025-2026 Justin Cranford.
//
//

package application

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
	cryptoutilSharedTelemetry "cryptoutil/internal/shared/telemetry"
)

func provisionDatabaseForTest(
	ctx context.Context,
	basic *Basic,
	settings *cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings,
) (*gorm.DB, func(), error) {
	startPostgresFn := func(context.Context, *cryptoutilSharedTelemetry.TelemetryService, string, string, string) (string, func(), error) {
		return "", nil, fmt.Errorf("unexpected PostgreSQL container start in unit test")
	}
	gormOpenFn := func(dialector gorm.Dialector, config *gorm.Config) (*gorm.DB, error) {
		return gorm.Open(dialector, config)
	}

	return provisionDatabaseInternal(ctx, basic, settings, startPostgresFn, sql.Open, gormOpenFn)
}

// TestProvisionDatabase_FileMemoryNamedFormat tests the file::memory:NAME format.
// Covers application_core.go:278-281 (file::memory:NAME branch).
func TestProvisionDatabase_FileMemoryNamedFormat(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		LogLevel:          testInfo,
		OTLPEndpoint:      testGrpcLocalhost4317,
		OTLPService:       "test-file-memory-named",
		OTLPVersion:       cryptoutilSharedMagic.ServiceVersion,
		OTLPEnvironment:   testTest,
		DevMode:           true,
		UnsealMode:        cryptoutilSharedMagic.DefaultUnsealModeSysInfo,
		DatabaseURL:       "file::memory:testnameddb_provision?cache=shared",
		DatabaseContainer: cryptoutilSharedMagic.DefaultDatabaseContainerDisabled,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	db, cleanup, err := provisionDatabaseForTest(ctx, basic, settings)
	require.NoError(t, err)
	require.NotNil(t, db)

	if cleanup != nil {
		defer cleanup()
	}
}

// TestProvisionDatabase_ContainerSuccess tests the PostgreSQL container success path.
// Covers application_core.go:303-307 (container started successfully).
func TestProvisionDatabase_ContainerSuccess(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stubStartPostgres := func(_ context.Context, _ *cryptoutilSharedTelemetry.TelemetryService, _, _, _ string) (string, func(), error) {
		return cryptoutilSharedMagic.SQLiteInMemoryDSN, func() {}, nil
	}

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		LogLevel:          testInfo,
		OTLPEndpoint:      testGrpcLocalhost4317,
		OTLPService:       "test-container-success",
		OTLPVersion:       cryptoutilSharedMagic.ServiceVersion,
		OTLPEnvironment:   testTest,
		DevMode:           true,
		UnsealMode:        cryptoutilSharedMagic.DefaultUnsealModeSysInfo,
		DatabaseURL:       testPostgresUserPassLocalhost5432DB,
		DatabaseContainer: valueRequired,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	// Container succeeds and PostgreSQL opening fails via the injected GORM
	// opener, covering the successful-container branch without opening a DB.
	_, cleanup, err := provisionDatabaseInternal(ctx, basic, settings, stubStartPostgres, sql.Open, func(gorm.Dialector, *gorm.Config) (*gorm.DB, error) {
		return nil, fmt.Errorf("injected GORM opener failure")
	})
	if cleanup != nil {
		defer cleanup()
	}

	require.ErrorContains(t, err, testFailedToOpenDatabaseError)
}

// TestProvisionDatabase_ContainerPreferredFallback tests the preferred container fallback path.
// Covers application_core.go:307-309 (preferred container fails, fallback to external).
func TestProvisionDatabase_ContainerPreferredFallback(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stubStartPostgres := func(_ context.Context, _ *cryptoutilSharedTelemetry.TelemetryService, _, _, _ string) (string, func(), error) {
		return "", nil, fmt.Errorf("forced container failure")
	}

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		LogLevel:          testInfo,
		OTLPEndpoint:      testGrpcLocalhost4317,
		OTLPService:       "test-container-preferred",
		OTLPVersion:       cryptoutilSharedMagic.ServiceVersion,
		OTLPEnvironment:   testTest,
		DevMode:           true,
		UnsealMode:        cryptoutilSharedMagic.DefaultUnsealModeSysInfo,
		DatabaseURL:       testPostgresUserPassLocalhost5432DB,
		DatabaseContainer: testPreferred,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	// Container fails (preferred mode), falls back to external DB URL.
	// External DB URL is invalid so openPostgreSQL will fail, but line 309 is covered.
	_, cleanup, err := provisionDatabaseInternal(ctx, basic, settings, stubStartPostgres, sql.Open, func(gorm.Dialector, *gorm.Config) (*gorm.DB, error) {
		return nil, fmt.Errorf("injected GORM opener failure")
	})
	if cleanup != nil {
		defer cleanup()
	}

	require.Error(t, err)
	require.Contains(t, err.Error(), testFailedToOpenDatabaseError)
}

// TestProvisionDatabase_ContainerRequiredFailure tests the required container failure path.
// Covers application_core.go:304-306 (required container fails, returns error).
func TestProvisionDatabase_ContainerRequiredFailure(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stubStartPostgres := func(_ context.Context, _ *cryptoutilSharedTelemetry.TelemetryService, _, _, _ string) (string, func(), error) {
		return "", nil, fmt.Errorf("forced required container failure")
	}

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		LogLevel:          testInfo,
		OTLPEndpoint:      testGrpcLocalhost4317,
		OTLPService:       "test-container-required-fail",
		OTLPVersion:       cryptoutilSharedMagic.ServiceVersion,
		OTLPEnvironment:   testTest,
		DevMode:           true,
		UnsealMode:        cryptoutilSharedMagic.DefaultUnsealModeSysInfo,
		DatabaseURL:       testPostgresUserPassLocalhost5432DB,
		DatabaseContainer: valueRequired,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	_, cleanup, err := provisionDatabaseInternal(ctx, basic, settings, stubStartPostgres, sql.Open, func(gorm.Dialector, *gorm.Config) (*gorm.DB, error) {
		t.Fatal("GORM opener must not be called when PostgreSQL container startup fails")

		return nil, fmt.Errorf("unexpected GORM opener call")
	})
	if cleanup != nil {
		defer cleanup()
	}

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to start required PostgreSQL testcontainer")
}

// TestOpenSQLite_SqlOpenError tests the sql.Open error path.
// Covers application_core.go:340-342 (sql.Open failure).
func TestOpenSQLite_SqlOpenError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stubSQLOpen := func(_, _ string) (*sql.DB, error) {
		return nil, fmt.Errorf("forced sql.Open failure")
	}

	_, err := openSQLiteInternal(ctx, cryptoutilSharedMagic.SQLiteInMemoryDSN, false, stubSQLOpen, func(gorm.Dialector, *gorm.Config) (*gorm.DB, error) {
		t.Fatal("GORM opener must not be called when sql.Open fails")

		return nil, fmt.Errorf("unexpected GORM opener call")
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to open SQLite database")
}

// TestOpenSQLite_GormOpenError tests the gorm.Open error path.
// Covers application_core.go:373-377 (gorm.Open failure).
func TestOpenSQLite_GormOpenError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stubGormOpen := func(_ gorm.Dialector, _ *gorm.Config) (*gorm.DB, error) {
		return nil, fmt.Errorf("forced gorm.Open failure")
	}

	_, err := openSQLiteInternal(ctx, cryptoutilSharedMagic.SQLiteInMemoryDSN, false, sql.Open, stubGormOpen)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to initialize GORM")
}
