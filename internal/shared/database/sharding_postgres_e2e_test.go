//go:build e2e

// Copyright (c) 2025-2026 Justin Cranford.
// SPDX-License-Identifier: AGPL-3.0-only

package database

import (
	"context"
	"testing"

	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestShardManager_SchemaLevel_PostgreSQL(t *testing.T) {
	t.Parallel()

	db := cryptoutilAppsFrameworkTestDB.NewPostgresTestContainer(context.Background(), t)

	tests := []struct {
		name         string
		schemaPrefix string
		migrate      bool
		dropSchema   bool
		checkCache   bool
	}{
		{
			name:         "creates schema and returns database",
			schemaPrefix: cryptoutilSharedMagic.SCHEMA_PREFIX_TENANT,
			migrate:      true,
		},
		{
			name:         "returns cached database",
			schemaPrefix: "cached_",
			migrate:      true,
			checkCache:   true,
		},
		{
			name:         "uses search path without migration",
			schemaPrefix: "nomig_",
		},
		{
			name:         "drops schema idempotently",
			schemaPrefix: "droptenant_",
			migrate:      true,
			dropSchema:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &ShardConfig{
				Strategy:        StrategySchemaLevel,
				SchemaPrefix:    tt.schemaPrefix,
				DefaultSchema:   cryptoutilSharedMagic.SubjectTypePublic,
				EnableMigration: tt.migrate,
			}
			manager := NewShardManager(db, cfg)
			tenantID := googleUuid.Must(googleUuid.NewV7())
			ctx := WithTenantContext(context.Background(), &TenantContext{TenantID: tenantID})

			tenantDB, err := manager.GetDB(ctx)
			require.NoError(t, err)
			require.NotNil(t, tenantDB)

			if tt.checkCache {
				cachedDB, err := manager.GetDB(ctx)
				require.NoError(t, err)
				tenantSQLDB, err := tenantDB.DB()
				require.NoError(t, err)
				cachedSQLDB, err := cachedDB.DB()
				require.NoError(t, err)
				require.Same(t, tenantSQLDB, cachedSQLDB)
			}

			if tt.dropSchema {
				require.NoError(t, manager.DropTenantSchema(tenantID))
				require.NoError(t, manager.DropTenantSchema(tenantID))
			}
		})
	}
}
