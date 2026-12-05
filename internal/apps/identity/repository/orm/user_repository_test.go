// Copyright (c) 2025-2026 Justin Cranford.
//
//

package orm

import (
	"context"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cryptoutilIdentityAppErr "cryptoutil/internal/apps/identity/apperr"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
)

func TestUserRepository_Create(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	user := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     true,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, user.Sub, retrieved.Sub)
}

func TestUserRepository_GetByID(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	tests := []struct {
		name    string
		id      googleUuid.UUID
		wantErr error
	}{
		{
			name:    testUserNotFound,
			id:      googleUuid.Must(googleUuid.NewV7()),
			wantErr: cryptoutilIdentityAppErr.ErrUserNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user, err := repo.GetByID(ctx, tc.id)
			require.ErrorIs(t, err, tc.wantErr)
			require.Nil(t, user)
		})
	}
}

func TestUserRepository_GetBySub(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	testUser := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     true,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, testUser)
	require.NoError(t, err)

	tests := []struct {
		name    string
		sub     string
		wantErr error
	}{
		{
			name:    testUserFound,
			sub:     testUser.Sub,
			wantErr: nil,
		},
		{
			name:    testUserNotFound,
			sub:     testNonexistent,
			wantErr: cryptoutilIdentityAppErr.ErrUserNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user, err := repo.GetBySub(ctx, tc.sub)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				require.Equal(t, tc.sub, user.Sub)
			}
		})
	}
}

func TestUserRepository_GetByUsername(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	testUser := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     true,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, testUser)
	require.NoError(t, err)

	tests := []struct {
		name     string
		username string
		wantErr  error
	}{
		{
			name:     testUserFound,
			username: testUser.PreferredUsername,
			wantErr:  nil,
		},
		{
			name:     testUserNotFound,
			username: testNonexistent,
			wantErr:  cryptoutilIdentityAppErr.ErrUserNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user, err := repo.GetByUsername(ctx, tc.username)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				require.Equal(t, tc.username, user.PreferredUsername)
			}
		})
	}
}

func TestUserRepository_GetByEmail(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	testUser := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     true,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, testUser)
	require.NoError(t, err)

	tests := []struct {
		name    string
		email   string
		wantErr error
	}{
		{
			name:    testUserFound,
			email:   testUser.Email,
			wantErr: nil,
		},
		{
			name:    testUserNotFound,
			email:   "nonexistent@example.com",
			wantErr: cryptoutilIdentityAppErr.ErrUserNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user, err := repo.GetByEmail(ctx, tc.email)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				require.Equal(t, tc.email, user.Email)
			}
		})
	}
}

func TestUserRepository_Update(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	user := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     false,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)

	user.EmailVerified = true
	err = repo.Update(ctx, user)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.True(t, retrieved.EmailVerified.Bool())
}

func TestUserRepository_Delete(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	user := &cryptoutilIdentityDomain.User{
		ID:                googleUuid.Must(googleUuid.NewV7()),
		Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
		PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
		Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
		EmailVerified:     true,
		PasswordHash:      testHash123,
		Enabled:           true,
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)

	err = repo.Delete(ctx, user.ID)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, user.ID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrUserNotFound)
	require.Nil(t, retrieved)
}

func TestUserRepository_List(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	userIDs := make([]googleUuid.UUID, 0, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
	for range cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries {
		user := &cryptoutilIdentityDomain.User{
			ID:                googleUuid.Must(googleUuid.NewV7()),
			Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
			PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
			Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
			EmailVerified:     true,
			PasswordHash:      testHash123,
			Enabled:           true,
		}
		err := repo.Create(ctx, user)
		require.NoError(t, err)

		userIDs = append(userIDs, user.ID)
	}

	scopedRepo := NewUserRepository(testDB.db.Where("id IN ?", userIDs))
	users, err := scopedRepo.List(ctx, 0, test3)
	require.NoError(t, err)
	require.Len(t, users, test3)

	users, err = scopedRepo.List(ctx, test3, test3)
	require.NoError(t, err)
	require.Len(t, users, 2)

	for _, id := range userIDs {
		user, err := repo.GetByID(ctx, id)
		require.NoError(t, err)
		require.Equal(t, id, user.ID)
	}
}

func TestUserRepository_Count(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewUserRepository(testDB.db)
	ctx := context.Background()

	userIDs := make([]googleUuid.UUID, 0, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)

	for range cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries {
		user := &cryptoutilIdentityDomain.User{
			ID:                googleUuid.Must(googleUuid.NewV7()),
			Sub:               googleUuid.Must(googleUuid.NewV7()).String(),
			PreferredUsername: googleUuid.Must(googleUuid.NewV7()).String(),
			Email:             googleUuid.Must(googleUuid.NewV7()).String() + "@example.com",
			EmailVerified:     true,
			PasswordHash:      testHash123,
			Enabled:           true,
		}
		err := repo.Create(ctx, user)
		require.NoError(t, err)

		userIDs = append(userIDs, user.ID)
	}

	scopedRepo := NewUserRepository(testDB.db.Where("id IN ?", userIDs))
	count, err := scopedRepo.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries), count)
}
