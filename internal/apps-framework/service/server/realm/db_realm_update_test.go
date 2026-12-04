// Copyright (c) 2025-2026 Justin Cranford.
//
//

package realm

import (
	"context"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite" // Use modernc CGO-free SQLite.
)

func TestDBRealmRepository_UpdatePassword(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()
	userID := googleUuid.Must(googleUuid.NewV7()).String()
	username := googleUuid.Must(googleUuid.NewV7()).String()

	// Create test user.
	user := &DBRealmUser{
		ID:       userID,
		RealmID:  realmID,
		Username: username,
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, user, "oldpassword")
	require.NoError(t, err)

	// Update password.
	err = repo.UpdatePassword(ctx, userID, "newpassword")
	require.NoError(t, err)

	// Verify old password fails.
	result, err := repo.Authenticate(ctx, realmID, username, "oldpassword")
	require.NoError(t, err)
	require.False(t, result.Authenticated)

	// Verify new password works.
	result, err = repo.Authenticate(ctx, realmID, username, "newpassword")
	require.NoError(t, err)
	require.True(t, result.Authenticated)
}

func TestDBRealmRepository_EnableDisableUser(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()
	userID := googleUuid.Must(googleUuid.NewV7()).String()
	username := googleUuid.Must(googleUuid.NewV7()).String()

	// Create test user.
	user := &DBRealmUser{
		ID:       userID,
		RealmID:  realmID,
		Username: username,
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, user, "password")
	require.NoError(t, err)

	// Disable user.
	err = repo.DisableUser(ctx, userID)
	require.NoError(t, err)

	found, err := repo.GetUser(ctx, userID)
	require.NoError(t, err)
	require.False(t, found.Enabled)

	// Enable user.
	err = repo.EnableUser(ctx, userID)
	require.NoError(t, err)

	found, err = repo.GetUser(ctx, userID)
	require.NoError(t, err)
	require.True(t, found.Enabled)
}

func TestDBRealmRepository_DeleteUser(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	userID := googleUuid.Must(googleUuid.NewV7()).String()

	// Create test user.
	user := &DBRealmUser{
		ID:       userID,
		RealmID:  googleUuid.Must(googleUuid.NewV7()).String(),
		Username: googleUuid.Must(googleUuid.NewV7()).String(),
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, user, "password")
	require.NoError(t, err)

	// Delete user.
	err = repo.DeleteUser(ctx, userID)
	require.NoError(t, err)

	// Verify user is deleted.
	found, err := repo.GetUser(ctx, userID)
	require.ErrorIs(t, err, ErrUserNotFound)
	require.Nil(t, found)
}

func TestDBRealmRepository_ListUsers(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()

	// Create test users.
	for i := 0; i < cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries; i++ {
		user := &DBRealmUser{
			ID:       googleUuid.Must(googleUuid.NewV7()).String(),
			RealmID:  realmID,
			Username: googleUuid.Must(googleUuid.NewV7()).String(),
			Enabled:  true,
		}
		err = repo.CreateUser(ctx, user, "password")
		require.NoError(t, err)
	}

	// List all users.
	users, err := repo.ListUsers(ctx, realmID, 0, 0)
	require.NoError(t, err)
	require.Len(t, users, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)

	// List with limit.
	users, err = repo.ListUsers(ctx, realmID, 2, 0)
	require.NoError(t, err)
	require.Len(t, users, 2)

	// List with offset.
	users, err = repo.ListUsers(ctx, realmID, 2, 2)
	require.NoError(t, err)
	require.Len(t, users, 2)
}

func TestDBRealmRepository_CountUsers(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()

	// Initially zero.
	count, err := repo.CountUsers(ctx, realmID)
	require.NoError(t, err)
	require.Equal(t, int64(0), count)

	// Create users.
	for i := 0; i < 3; i++ {
		user := &DBRealmUser{
			ID:       googleUuid.Must(googleUuid.NewV7()).String(),
			RealmID:  realmID,
			Username: googleUuid.Must(googleUuid.NewV7()).String(),
			Enabled:  true,
		}
		err = repo.CreateUser(ctx, user, "password")
		require.NoError(t, err)
	}

	// Count again.
	count, err = repo.CountUsers(ctx, realmID)
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestDBRealmRepository_UpdateUser(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()
	userID := googleUuid.Must(googleUuid.NewV7()).String()

	user := &DBRealmUser{
		ID:       userID,
		RealmID:  realmID,
		Username: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:    "old@example.com",
		Roles:    "[]",
		Enabled:  true,
	}

	err = repo.CreateUser(ctx, user, "password")
	require.NoError(t, err)

	user.Email = "new@example.com"
	user.Roles = `["admin","user"]`

	err = repo.UpdateUser(ctx, user)
	require.NoError(t, err)

	updated, err := repo.GetUser(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, "new@example.com", updated.Email)
	require.Equal(t, `["admin","user"]`, updated.Roles)
}
