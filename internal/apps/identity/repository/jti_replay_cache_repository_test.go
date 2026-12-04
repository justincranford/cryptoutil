// Copyright (c) 2025-2026 Justin Cranford.
//
//

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
)

const (
	testDuplicateKeyInput     = "duplicate-key"
	testDuplicateKeySubstring = "duplicate"
	testKeySubstring          = "key"
)

// setupTestDB creates an in-memory SQLite database for testing.
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := cryptoutilTestHelpDB.NewInMemorySQLiteDB(t)
	db.Logger = logger.Default.LogMode(logger.Silent)

	// Auto-migrate JTI replay cache table.
	require.NoError(t, db.AutoMigrate(&cryptoutilIdentityDomain.JTIReplayCache{}))

	return db
}

// TestJTIReplayCacheRepository_Store tests storing JTI entries.
func TestJTIReplayCacheRepository_Store(t *testing.T) {
	t.Parallel()

	db := testDB
	repo := NewJTIReplayCacheRepository(db)

	ctx := context.Background()
	jti := "test-jti-" + googleUuid.Must(googleUuid.NewV7()).String()
	clientID := googleUuid.Must(googleUuid.NewV7())
	expiresAt := time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute)

	// First store should succeed
	err := repo.Store(ctx, jti, clientID, expiresAt)
	require.NoError(t, err)

	// Second store with same JTI should fail (replay detected)
	err = repo.Store(ctx, jti, clientID, expiresAt)
	require.Error(t, err)
	require.Contains(t, err.Error(), "JTI replay detected")
}

// TestJTIReplayCacheRepository_Exists tests checking JTI existence.
func TestJTIReplayCacheRepository_Exists(t *testing.T) {
	t.Parallel()

	db := testDB
	repo := NewJTIReplayCacheRepository(db)

	ctx := context.Background()
	jti := "test-jti-" + googleUuid.Must(googleUuid.NewV7()).String()
	clientID := googleUuid.Must(googleUuid.NewV7())
	expiresAt := time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute)

	// JTI should not exist initially
	exists, err := repo.Exists(ctx, jti)
	require.NoError(t, err)
	require.False(t, exists)

	// Store JTI
	err = repo.Store(ctx, jti, clientID, expiresAt)
	require.NoError(t, err)

	// JTI should now exist
	exists, err = repo.Exists(ctx, jti)
	require.NoError(t, err)
	require.True(t, exists)
}

// TestJTIReplayCacheRepository_DeleteExpired tests deleting expired JTI entries.
func TestJTIReplayCacheRepository_DeleteExpired(t *testing.T) {
	t.Parallel()

	db := testDB
	repo := NewJTIReplayCacheRepository(db)

	ctx := context.Background()
	clientID := googleUuid.Must(googleUuid.NewV7())

	// Store expired JTI (already expired)
	expiredJTI := "expired-jti-" + googleUuid.Must(googleUuid.NewV7()).String()
	err := repo.Store(ctx, expiredJTI, clientID, time.Now().UTC().Add(-time.Minute))
	require.NoError(t, err)

	// Store valid JTI (expires in future)
	validJTI := "valid-jti-" + googleUuid.Must(googleUuid.NewV7()).String()
	err = repo.Store(ctx, validJTI, clientID, time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials*time.Minute))
	require.NoError(t, err)

	// Delete expired entries
	deleted, err := repo.DeleteExpired(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, deleted, int64(1), "At least expired JTI should be deleted")

	// Expired JTI should be gone
	exists, err := repo.Exists(ctx, expiredJTI)
	require.NoError(t, err)
	require.False(t, exists, "Expired JTI should be deleted")

	// Valid JTI should still exist
	exists, err = repo.Exists(ctx, validJTI)
	require.NoError(t, err)
	require.True(t, exists, "Valid JTI should still exist")
}

func TestJTIReplayCacheRepository_DatabaseErrors(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	repo := NewJTIReplayCacheRepository(db)
	ctx := context.Background()

	err = repo.Store(ctx, "closed-db-jti", googleUuid.Must(googleUuid.NewV7()), time.Now().UTC())
	require.ErrorContains(t, err, "failed to store JTI")

	exists, err := repo.Exists(ctx, "closed-db-jti")
	require.ErrorContains(t, err, "failed to check JTI existence")
	require.False(t, exists)

	deleted, err := repo.DeleteExpired(ctx)
	require.ErrorContains(t, err, "failed to delete expired JTI entries")
	require.Zero(t, deleted)
}

func TestIsDuplicateKeyError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "sqlite duplicate", err: fmt.Errorf("UNIQUE constraint failed: cache.jti"), want: true},
		{name: "postgres duplicate", err: fmt.Errorf("duplicate key value violates unique constraint"), want: true},
		{name: "other error", err: fmt.Errorf("database unavailable"), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, isDuplicateKeyError(tc.err))
		})
	}
}

func TestContainsSubstring(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		sub      string
		expected bool
	}{
		{name: "match at start", input: testDuplicateKeyInput, sub: testDuplicateKeySubstring, expected: true},
		{name: "match in middle", input: testDuplicateKeyInput, sub: "ate-", expected: true},
		{name: "match at end", input: testDuplicateKeyInput, sub: testKeySubstring, expected: true},
		{name: "no match", input: testDuplicateKeyInput, sub: "absent", expected: false},
		{name: "substring longer than input", input: testKeySubstring, sub: testDuplicateKeySubstring, expected: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.expected, containsSubstring(tc.input, tc.sub))
		})
	}
}
