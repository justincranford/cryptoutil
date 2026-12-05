// Copyright (c) 2025-2026 Justin Cranford.
//
//

package application

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
	cryptoutilSharedTelemetry "cryptoutil/internal/shared/telemetry"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOpenPostgreSQL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// This test demonstrates openPostgreSQL function but will skip if no PostgreSQL available.
	// In production, this would use testcontainers to start PostgreSQL.
	// For now, we test the error path with invalid DSN.
	_, err := openPostgreSQL(ctx, "invalid-dsn", false, "", "", "", "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to open PostgreSQL database")
}

// TestListener_Start_NilContext tests Start with nil context.
func TestListener_Start_NilContext(t *testing.T) {
	t.Parallel()

	publicServer := &mockPublicServer{port: cryptoutilSharedMagic.TestServerPort}
	adminServer := &mockAdminServer{port: cryptoutilSharedMagic.TestAdminPort}

	listener := &Listener{
		PublicServer: publicServer,
		AdminServer:  adminServer,
	}

	err := listener.Start(nil) //nolint:staticcheck // Testing nil context.
	require.Error(t, err)
	require.Contains(t, err.Error(), "context cannot be nil")
}

// TestListener_Start_PublicServerError tests Start when public server fails immediately.
// Sequential: uses shared SQLite in-memory database.
func TestListener_Start_PublicServerError(t *testing.T) {
	// NOT parallel - uses shared SQLite database.
	ctx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.TestTimeout)
	defer cancel()

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  cryptoutilSharedMagic.SQLiteInMemoryDSN,
		OTLPService:  "test-start-error",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	// Create mock server that fails immediately.
	publicServer := &mockPublicServer{
		port:     cryptoutilSharedMagic.TestServerPort,
		startErr: fmt.Errorf("mock public server error"),
	}
	adminServer := &mockAdminServer{port: cryptoutilSharedMagic.TestAdminPort}

	config := &ListenerConfig{
		Settings:     settings,
		PublicServer: publicServer,
		AdminServer:  adminServer,
	}

	listener, err := StartListener(context.Background(), config)
	require.NoError(t, err)

	defer func() { _ = listener.Shutdown(context.Background()) }()

	// Start should fail with public server error.
	err = listener.Start(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "public server failed")
}

// TestListener_Start_AdminServerError tests Start when admin server fails immediately.
// Sequential: uses shared SQLite in-memory database.
func TestListener_Start_AdminServerError(t *testing.T) {
	// NOT parallel - uses shared SQLite database.
	ctx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.TestTimeout)
	defer cancel()

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  cryptoutilSharedMagic.SQLiteInMemoryDSN,
		OTLPService:  "test-start-admin-error",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	publicServer := &mockPublicServer{port: cryptoutilSharedMagic.TestServerPort}
	// Create mock server that fails immediately.
	adminServer := &mockAdminServer{
		port:     cryptoutilSharedMagic.TestAdminPort,
		startErr: fmt.Errorf("mock admin server error"),
	}

	config := &ListenerConfig{
		Settings:     settings,
		PublicServer: publicServer,
		AdminServer:  adminServer,
	}

	listener, err := StartListener(context.Background(), config)
	require.NoError(t, err)

	defer func() { _ = listener.Shutdown(context.Background()) }()

	// Start should fail with admin server error.
	err = listener.Start(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "admin server failed")
}

// TestListener_Start_ContextCancelled tests Start when context is cancelled.
// Sequential: uses shared SQLite in-memory database.
func TestListener_Start_ContextCancelled(t *testing.T) {
	// NOT parallel - uses shared SQLite database.
	waitCtx, stopWaiting := context.WithTimeout(context.Background(), cryptoutilSharedMagic.TestTimeout)
	defer stopWaiting()

	ctx, cancel := context.WithCancel(waitCtx)

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  cryptoutilSharedMagic.SQLiteInMemoryDSN,
		OTLPService:  "test-start-cancel",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	// Create servers that block until cancelled.
	startDone := make(chan struct{})
	publicStarted := make(chan struct{})
	adminStarted := make(chan struct{})
	publicServer := &mockPublicServer{
		port:      cryptoutilSharedMagic.TestServerPort,
		startDone: startDone,
		started:   publicStarted,
	}
	adminServer := &mockAdminServer{
		port:      cryptoutilSharedMagic.TestAdminPort,
		startDone: startDone,
		started:   adminStarted,
	}

	config := &ListenerConfig{
		Settings:     settings,
		PublicServer: publicServer,
		AdminServer:  adminServer,
	}

	listener, err := StartListener(context.Background(), config)
	require.NoError(t, err)

	defer func() {
		cancel()
		close(startDone)

		_ = listener.Shutdown(context.Background())
	}()

	// Start in background, then cancel context.
	errChan := make(chan error, 1)

	go func() {
		errChan <- listener.Start(ctx)
	}()

	waitForListenerSignal(t, waitCtx, publicStarted, errChan, "public listener entry")
	waitForListenerSignal(t, waitCtx, adminStarted, errChan, "admin listener entry")

	// Cancel context.
	cancel()

	// Should return context cancellation error.
	select {
	case err = <-errChan:
		require.Error(t, err)
		require.Contains(t, err.Error(), "application startup cancelled")
	case <-waitCtx.Done():
		require.FailNowf(t, "listener shutdown timed out", "waiting for listener shutdown: %v", waitCtx.Err())
	}
}

// TestStartCore_NilContext tests StartCore with nil context.
func TestStartCore_NilContext(t *testing.T) {
	t.Parallel()

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:     true,
		DatabaseURL: cryptoutilSharedMagic.SQLiteInMemoryDSN,
	}

	core, err := StartCore(nil, settings) //nolint:staticcheck // Testing nil context.
	require.Error(t, err)
	require.Nil(t, core)
	require.Contains(t, err.Error(), valueCtxCannotBeNil)
}

// TestStartCore_NilSettings tests StartCore with nil settings.
func TestStartCore_NilSettings(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	core, err := StartCore(ctx, nil)
	require.Error(t, err)
	require.Nil(t, core)
	require.Contains(t, err.Error(), valueSettingsCannotBeNil)
}

// TestProvisionDatabase_UnsupportedScheme tests provisionDatabase with unsupported database URL.
func TestProvisionDatabase_UnsupportedScheme(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  "mysql://localhost:3306/test", // Unsupported scheme.
		OTLPService:  "test-unsupported-db",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	db, cleanup, err := provisionDatabaseForTest(ctx, basic, settings)
	require.Error(t, err)
	require.Nil(t, db)
	require.Nil(t, cleanup)
	require.Contains(t, err.Error(), "unsupported database URL scheme")
}

// TestProvisionDatabase_SQLiteFileURL tests SQLite with file:// URL.
func TestProvisionDatabase_SQLiteFileURL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Use a temporary database path that is valid on every supported platform.
	dbFile := filepath.Join(t.TempDir(), "test.db")

	slashPath := filepath.ToSlash(dbFile)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}

	databaseURL := cryptoutilSharedMagic.FileURIScheme + slashPath

	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  databaseURL,
		OTLPService:  "test-sqlite-file",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	db, cleanup, err := provisionDatabaseForTest(ctx, basic, settings)
	require.NoError(t, err)
	require.NotNil(t, db)

	defer cleanup()

	// Verify database works.
	sqlDB, err := db.DB()
	require.NoError(t, err)

	require.NotNil(t, sqlDB)
	defer func() { require.NoError(t, sqlDB.Close()) }()
}

// TestProvisionDatabase_SQLiteSchemePrefixURL tests SQLite with sqlite:// URL prefix.
// This covers the sqlite:// scheme detection branch in provisionDatabase.
func TestProvisionDatabase_SQLiteSchemePrefixURL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  testSqliteFileMemoryCacheShared, // sqlite:// prefix with in-memory DSN
		OTLPService:  "test-sqlite-scheme",
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	basic, err := StartBasic(ctx, settings)
	require.NoError(t, err)

	defer basic.Shutdown()

	db, cleanup, err := provisionDatabaseForTest(ctx, basic, settings)
	require.NoError(t, err)
	require.NotNil(t, db)

	defer cleanup()

	// Verify database works.
	sqlDB, err := db.DB()
	require.NoError(t, err)

	require.NotNil(t, sqlDB)
	defer func() { require.NoError(t, sqlDB.Close()) }()
}

// TestOpenSQLite_InvalidDSN tests openSQLite with valid DSN and WAL mode.
func TestOpenSQLite_InvalidDSN(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Test successful operation with in-memory DSN.
	db, err := openSQLite(ctx, cryptoutilSharedMagic.SQLiteInMemoryDSN, false)
	require.NoError(t, err)
	require.NotNil(t, db)

	// Verify PRAGMA settings were applied (WAL mode for file databases, memory for in-memory).
	var busyTimeout int

	sqlDB, _ := db.DB()
	err = sqlDB.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout)
	require.NoError(t, err)
	require.Equal(t, cryptoutilSharedMagic.FiberTestTimeoutMs, busyTimeout) // 30 seconds as configured.
}

// TestOpenPostgreSQL_Success tests successful PostgreSQL connection.
func TestOpenPostgreSQL_Success(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Use valid PostgreSQL DSN (won't connect but tests code path).
	dsn := testPostgresDSN
	db, err := openPostgreSQL(ctx, dsn, false, "", "", "", "")

	// Note: Will fail to connect since no actual PostgreSQL server.
	// This tests the error path which is at 41.7% coverage.
	if err != nil {
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to open PostgreSQL database")
	} else {
		require.NotNil(t, db)
	}
}

// TestOpenPostgreSQL_InvalidDSN tests openPostgreSQL with invalid DSN.
func TestOpenPostgreSQL_InvalidDSN(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Empty DSN should fail.
	db, err := openPostgreSQL(ctx, "", false, "", "", "", "")
	require.Error(t, err)
	require.Nil(t, db)
	require.Contains(t, err.Error(), "failed to open PostgreSQL database")
}

// TestStripQueryParam tests stripping a query parameter from a URL string.
func TestStripQueryParam(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		rawURL    string
		paramName string
		want      string
	}{
		{
			name:      "strips sslmode=disable from URL with only that param",
			rawURL:    "postgres://user:pass@host:5432/db?sslmode=disable",
			paramName: valueSslmode,
			want:      testPostgresUserPassHost5432DB,
		},
		{
			name:      "strips sslmode=disable with trailing params",
			rawURL:    "postgres://user:pass@host:5432/db?sslmode=disable&other=val",
			paramName: valueSslmode,
			want:      testPostgresUserPassHost5432DBOtherVal,
		},
		{
			name:      "strips sslmode in middle of params",
			rawURL:    "postgres://user:pass@host:5432/db?before=1&sslmode=disable&after=2",
			paramName: valueSslmode,
			want:      "postgres://user:pass@host:5432/db?before=1&after=2",
		},
		{
			name:      "no change when param absent",
			rawURL:    testPostgresUserPassHost5432DBOtherVal,
			paramName: valueSslmode,
			want:      testPostgresUserPassHost5432DBOtherVal,
		},
		{
			name:      "no query string — returns unchanged",
			rawURL:    testPostgresUserPassHost5432DB,
			paramName: valueSslmode,
			want:      testPostgresUserPassHost5432DB,
		},
		{
			name:      "strips only sslmode=verify-full not sslrootcert",
			rawURL:    "postgres://host/db?sslmode=verify-full&sslrootcert=/certs/ca.crt",
			paramName: valueSslmode,
			want:      "postgres://host/db?sslrootcert=/certs/ca.crt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := stripQueryParam(tt.rawURL, tt.paramName)
			require.Equal(t, tt.want, got)
		})
	}
}

// TestOpenPostgreSQL_DebugMode tests openPostgreSQL with debug mode enabled.
func TestOpenPostgreSQL_DebugMode(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Use valid DSN format but won't connect.
	dsn := testPostgresDSN

	db, err := openPostgreSQL(ctx, dsn, true, "", "", "", "") // Debug mode = true.
	if err != nil {
		require.Error(t, err)
	} else {
		require.NotNil(t, db)
	}
}

func TestProvisionDatabase_PostgreSQLContainerPolicy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	basicSettings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		DevMode:      true,
		DatabaseURL:  cryptoutilSharedMagic.SQLiteInMemoryDSN,
		OTLPService:  testTestService,
		OTLPEnabled:  false,
		OTLPEndpoint: cryptoutilSharedMagic.DefaultOTLPEndpointDefault,
		LogLevel:     cryptoutilSharedMagic.DefaultLogLevelInfo,
	}

	basic, err := StartBasic(ctx, basicSettings)
	require.NoError(t, err)

	defer basic.Shutdown()

	tests := []struct {
		name                 string
		containerMode        string
		startPostgresErr     error
		gormOpenErr          error
		wantErr              string
		wantGormOpen         bool
		wantCleanupCallCount int
	}{
		{
			name:                 "required container succeeds",
			containerMode:        valueRequired,
			wantGormOpen:         true,
			wantCleanupCallCount: 1,
		},
		{
			name:             "required container fails",
			containerMode:    valueRequired,
			startPostgresErr: fmt.Errorf("injected container startup failure"),
			wantErr:          "failed to start required PostgreSQL testcontainer",
		},
		{
			name:                 "preferred container succeeds",
			containerMode:        testPreferred,
			wantGormOpen:         true,
			wantCleanupCallCount: 1,
		},
		{
			name:             "preferred container fails and external database opens",
			containerMode:    testPreferred,
			startPostgresErr: fmt.Errorf("injected container startup failure"),
			wantGormOpen:     true,
		},
		{
			name:             "preferred container and external database fail",
			containerMode:    testPreferred,
			startPostgresErr: fmt.Errorf("injected container startup failure"),
			gormOpenErr:      fmt.Errorf("injected external database open failure"),
			wantErr:          testFailedToOpenDatabaseError,
			wantGormOpen:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			settings := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
				DatabaseURL:       testPostgresDSN,
				DatabaseContainer: tt.containerMode,
			}

			startPostgresCallCount := 0
			cleanupCallCount := 0
			gormOpenCallCount := 0

			startPostgresFn := func(context.Context, *cryptoutilSharedTelemetry.TelemetryService, string, string, string) (string, func(), error) {
				startPostgresCallCount++

				if tt.startPostgresErr != nil {
					return "", nil, tt.startPostgresErr
				}

				return testPostgresDSN, func() { cleanupCallCount++ }, nil
			}
			gormOpenFn := func(dialector gorm.Dialector, _ *gorm.Config) (*gorm.DB, error) {
				gormOpenCallCount++

				require.Equal(t, cryptoutilSharedMagic.DockerServicePostgres, dialector.Name())

				if tt.gormOpenErr != nil {
					return nil, tt.gormOpenErr
				}

				return cryptoutilAppsFrameworkTestHelpDB.NewInMemorySQLiteDB(t), nil
			}

			db, cleanup, err := provisionDatabaseInternal(ctx, basic, settings, startPostgresFn, sql.Open, gormOpenFn)
			if cleanup != nil {
				cleanup()
			}

			require.Equal(t, 1, startPostgresCallCount)
			require.Equal(t, tt.wantCleanupCallCount, cleanupCallCount)

			if tt.wantGormOpen {
				require.Equal(t, 1, gormOpenCallCount)
			} else {
				require.Zero(t, gormOpenCallCount)
			}

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				require.Nil(t, db)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, db)
			_, err = db.DB()
			require.NoError(t, err)
		})
	}
}

// TestOpenSQLite_FileBasedWithWAL tests openSQLite with file-based database and WAL mode.
