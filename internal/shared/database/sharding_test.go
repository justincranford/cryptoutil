// Copyright (c) 2025-2026 Justin Cranford.
// SPDX-License-Identifier: AGPL-3.0-only
package database

import (
	"context"
	"fmt"
	"log"
	"os"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var sharedTestDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		log.Fatalf("failed to create shared sharding test database: %v", err)
	}

	sharedTestDB = db

	exitCode := m.Run()

	if cleanupErr := cleanup(); cleanupErr != nil {
		log.Printf("failed to close shared sharding test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	return sharedTestDB
}

func TestDefaultShardConfig(t *testing.T) {
	t.Parallel()

	cfg := DefaultShardConfig()
	require.Equal(t, StrategyRowLevel, cfg.Strategy)
	require.Equal(t, cryptoutilSharedMagic.SCHEMA_PREFIX_TENANT, cfg.SchemaPrefix)
	require.Equal(t, cryptoutilSharedMagic.SubjectTypePublic, cfg.DefaultSchema)
	require.True(t, cfg.EnableMigration)
}

func TestNewShardManager(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)

	t.Run("with config", func(t *testing.T) {
		t.Parallel()

		cfg := DefaultShardConfig()
		m := NewShardManager(db, cfg)
		require.NotNil(t, m)
		require.Equal(t, cfg, m.config)
	})

	t.Run("nil config uses default", func(t *testing.T) {
		t.Parallel()

		m := NewShardManager(db, nil)
		require.NotNil(t, m)
		require.NotNil(t, m.config)
		require.Equal(t, StrategyRowLevel, m.config.Strategy)
	})
}

func TestShardManager_GetDBNContext(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	m := NewShardManager(db, cfg)

	t.Run("no tenant context", func(t *testing.T) {
		t.Parallel()

		_, err := m.GetDB(context.Background())
		require.ErrorIs(t, err, ErrNoTenantContext)
	})

	t.Run(testNilTenantID, func(t *testing.T) {
		t.Parallel()

		ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: googleUuid.Nil})
		_, err := m.GetDB(ctx)
		require.ErrorIs(t, err, ErrInvalidTenantID)
	})
}

func TestShardManager_GetDB_RowLevel(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	cfg.Strategy = StrategyRowLevel
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.New()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	tenantDB, err := m.GetDB(ctx)
	require.NoError(t, err)
	require.NotNil(t, tenantDB)
}

func TestShardManager_GetDB_DatabaseLevel(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	cfg.Strategy = StrategyDatabaseLevel
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.New()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	_, err := m.GetDB(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "database-level sharding not yet implemented")
}

func TestShardManager_GetDB_UnknownStrategy(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	cfg.Strategy = ShardStrategy(99) // Unknown strategy.
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.New()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	_, err := m.GetDB(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unknown shard strategy")
}

func TestShardManager_GetTenantSchemaName(t *testing.T) {
	t.Parallel()
	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.Must(googleUuid.NewV7())
	name := m.GetTenantSchemaName(tenantID)
	require.Equal(t, cryptoutilSharedMagic.SCHEMA_PREFIX_TENANT+tenantID.String(), name)
}

func TestShardManager_GetDB_SchemaLevel_InvalidCache(t *testing.T) {
	t.Parallel()

	// Use SQLite — the corrupt cache test never queries the DB, it only checks
	// the type assertion after a direct schemaCache.Store of a non-*gorm.DB value.
	db := setupTestDB(t)

	cfg := &ShardConfig{
		Strategy:        StrategySchemaLevel,
		SchemaPrefix:    "invalid_cache_",
		DefaultSchema:   cryptoutilSharedMagic.SubjectTypePublic,
		EnableMigration: false, // No migration needed — cache is pre-populated.
	}
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.Must(googleUuid.NewV7())
	schemaName := cfg.SchemaPrefix + tenantID.String()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	// Inject a non-*gorm.DB value directly into the cache to trigger the type assertion failure.
	m.schemaCache.Store(schemaName, "not-a-gorm-db")

	_, err := m.GetDB(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid cached DB type")
}

func TestShardManager_GetDB_SchemaLevel_EnsureSchemaError(t *testing.T) {
	t.Parallel()

	// Use SQLite which does not support CREATE SCHEMA — triggers ensureSchema failure.
	db := setupTestDB(t)

	cfg := &ShardConfig{
		Strategy:        StrategySchemaLevel,
		SchemaPrefix:    "schema_err_",
		DefaultSchema:   cryptoutilSharedMagic.SubjectTypePublic,
		EnableMigration: true, // Forces ensureSchema call — fails on SQLite.
	}
	m := NewShardManager(db, cfg)
	tenantID := googleUuid.Must(googleUuid.NewV7())
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	_, err := m.GetDB(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to create schema")
}

func TestShardManager_GetDB_SchemaLevel_CachesSession(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	cfg := &ShardConfig{
		Strategy:        StrategySchemaLevel,
		SchemaPrefix:    cryptoutilSharedMagic.SCHEMA_PREFIX_TENANT,
		DefaultSchema:   cryptoutilSharedMagic.SubjectTypePublic,
		EnableMigration: true,
	}
	manager := NewShardManager(db, cfg)
	tenantID := googleUuid.Must(googleUuid.NewV7())
	schemaName := cfg.SchemaPrefix + tenantID.String()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	var queries []string

	manager.execFn = func(_ *gorm.DB, query string) error {
		queries = append(queries, query)

		return nil
	}

	firstDB, err := manager.GetDB(ctx)
	require.NoError(t, err)
	require.NotNil(t, firstDB)

	secondDB, err := manager.GetDB(ctx)
	require.NoError(t, err)
	require.NotNil(t, secondDB)

	require.Equal(t, []string{
		fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, schemaName),
		fmt.Sprintf(`SET search_path TO "%s"`, schemaName),
	}, queries)
}

func TestShardManager_DropTenantSchema(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	cfg := DefaultShardConfig()
	manager := NewShardManager(db, cfg)
	tenantID := googleUuid.Must(googleUuid.NewV7())
	schemaName := manager.GetTenantSchemaName(tenantID)
	manager.schemaCache.Store(schemaName, db.Session(&gorm.Session{NewDB: true}))

	var query string

	manager.execFn = func(_ *gorm.DB, gotQuery string) error {
		query = gotQuery

		return nil
	}

	require.NoError(t, manager.DropTenantSchema(tenantID))

	_, cached := manager.schemaCache.Load(schemaName)
	require.False(t, cached)
	require.Equal(t, fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName), query)
}

func TestShardStrategyString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		strategy ShardStrategy
		expected string
	}{
		{StrategyRowLevel, cryptoutilSharedMagic.STRATEGY_ROW_LEVEL},
		{StrategySchemaLevel, cryptoutilSharedMagic.STRATEGY_SCHEMA_LEVEL},
		{StrategyDatabaseLevel, cryptoutilSharedMagic.STRATEGY_DATABASE_LEVEL},
		{ShardStrategy(99), cryptoutilSharedMagic.STRATEGY_UNKNOWN},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.expected, tt.strategy.String())
		})
	}
}

func TestValidateSchemaName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "valid alphanumeric", input: "tenant_abc123", wantErr: false},
		{name: "valid with hyphens", input: fmt.Sprintf("tenant-%s", googleUuid.Must(googleUuid.NewV7())), wantErr: false},
		{name: "valid underscores", input: "schema_prefix_test", wantErr: false},
		{name: "invalid dollar sign", input: "tenant$bad", wantErr: true},
		{name: "invalid space", input: "tenant bad", wantErr: true},
		{name: "invalid semicolon", input: "tenant;drop", wantErr: true},
		{name: "invalid quotes", input: `tenant"inject`, wantErr: true},
		{name: "empty string", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validateSchemaName(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), "invalid schema name")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestShardManager_GetDB_InvalidSchemaPrefix(t *testing.T) {
	t.Parallel()

	sm := &ShardManager{
		config: &ShardConfig{
			Strategy:     StrategySchemaLevel,
			SchemaPrefix: testInvalidPrefix,
		},
	}

	tenantID := googleUuid.New()
	ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

	_, err := sm.GetDB(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid schema name")
}

func TestShardManager_DropTenantSchema_InvalidSchemaPrefix(t *testing.T) {
	t.Parallel()

	sm := &ShardManager{
		config: &ShardConfig{
			Strategy:     StrategySchemaLevel,
			SchemaPrefix: testInvalidPrefix,
		},
	}

	tenantID := googleUuid.New()
	err := sm.DropTenantSchema(tenantID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid schema name")
}
