// Copyright (c) 2025-2026 Justin Cranford.
//
//

package realm

import (
	"context"
	"testing"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	return testDB
}

func TestNewDBRealmRepository(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		db      *gorm.DB
		policy  *PasswordPolicyConfig
		wantErr bool
	}{
		{
			name:    testNilDatabase,
			db:      nil,
			policy:  nil,
			wantErr: true,
		},
		{
			name:    "valid database with default policy",
			db:      setupTestDB(t),
			policy:  nil,
			wantErr: false,
		},
		{
			name:    "valid database with custom policy",
			db:      setupTestDB(t),
			policy:  &PasswordPolicyConfig{Algorithm: cryptoutilSharedMagic.PBKDF2DefaultAlgorithm, Iterations: cryptoutilSharedMagic.PBKDF2Iterations, SaltBytes: cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes, HashBytes: cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repo, err := NewDBRealmRepository(tc.db, tc.policy)
			if tc.wantErr {
				require.Error(t, err)
				require.Nil(t, repo)
			} else {
				require.NoError(t, err)
				require.NotNil(t, repo)
			}
		})
	}
}

func TestDBRealmRepository_Migrate(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	err = repo.Migrate(ctx)
	require.NoError(t, err)

	// Verify table exists.
	var count int64

	err = db.Raw("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='kms_realm_users'").Scan(&count).Error
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestDBRealmRepository_CreateUser(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()
	tests := []struct {
		name     string
		user     *DBRealmUser
		password string
		wantErr  bool
	}{
		{
			name:     "nil user",
			user:     nil,
			password: googleUuid.Must(googleUuid.NewV7()).String(),
			wantErr:  true,
		},
		{
			name: "empty password",
			user: &DBRealmUser{
				ID:       googleUuid.Must(googleUuid.NewV7()).String(),
				RealmID:  googleUuid.Must(googleUuid.NewV7()).String(),
				Username: googleUuid.Must(googleUuid.NewV7()).String(),
				Enabled:  true,
			},
			password: "",
			wantErr:  true,
		},
		{
			name: "valid user",
			user: &DBRealmUser{
				ID:       googleUuid.Must(googleUuid.NewV7()).String(),
				RealmID:  realmID,
				Username: googleUuid.Must(googleUuid.NewV7()).String(),
				Email:    "valid@example.com",
				Roles:    `["user"]`,
				Enabled:  true,
			},
			password: "validpassword",
			wantErr:  false,
		},
	}

	for _, tc := range tests {
		if tc.user != nil {
			tc.user.ID = googleUuid.Must(googleUuid.NewV7()).String()
			tc.user.RealmID = realmID
			tc.user.Username = googleUuid.Must(googleUuid.NewV7()).String()
		}

		t.Run(tc.name, func(t *testing.T) {
			err := repo.CreateUser(ctx, tc.user, tc.password)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.NotEmpty(t, tc.user.PasswordHash)
				require.NotZero(t, tc.user.CreatedAt)
			}
		})
	}
}

func TestDBRealmRepository_GetUser(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	// Create test user.
	userID := googleUuid.Must(googleUuid.NewV7()).String()
	user := &DBRealmUser{
		ID:       userID,
		RealmID:  googleUuid.Must(googleUuid.NewV7()).String(),
		Username: googleUuid.Must(googleUuid.NewV7()).String(),
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, user, "password")
	require.NoError(t, err)

	// Get existing user.
	found, err := repo.GetUser(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, user.Username, found.Username)

	// Get non-existent user.
	notFound, err := repo.GetUser(ctx, testNonexistent)
	require.ErrorIs(t, err, ErrUserNotFound)
	require.Nil(t, notFound)
}

func TestDBRealmRepository_GetUserByUsername(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	// Create test user.
	userID := googleUuid.Must(googleUuid.NewV7()).String()
	username := googleUuid.Must(googleUuid.NewV7()).String()
	user := &DBRealmUser{
		ID:       userID,
		RealmID:  googleUuid.Must(googleUuid.NewV7()).String(),
		Username: username,
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, user, "password")
	require.NoError(t, err)

	// Get existing user.
	found, err := repo.GetUserByUsername(ctx, user.RealmID, username)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, userID, found.ID)

	// Get non-existent user.
	notFound, err := repo.GetUserByUsername(ctx, testRealm1, testNonexistent)
	require.ErrorIs(t, err, ErrUserNotFound)
	require.Nil(t, notFound)

	// Wrong realm.
	wrongRealm, err := repo.GetUserByUsername(ctx, googleUuid.Must(googleUuid.NewV7()).String(), username)
	require.ErrorIs(t, err, ErrUserNotFound)
	require.Nil(t, wrongRealm)
}

func TestDBRealmRepository_Authenticate(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	policy := DefaultPasswordPolicy()

	repo, err := NewDBRealmRepository(db, &policy)
	require.NoError(t, err)

	ctx := context.Background()
	realmID := googleUuid.Must(googleUuid.NewV7()).String()
	activeUsername := googleUuid.Must(googleUuid.NewV7()).String()
	disabledUsername := googleUuid.Must(googleUuid.NewV7()).String()
	// Create test users.
	activeUser := &DBRealmUser{
		ID:       googleUuid.Must(googleUuid.NewV7()).String(),
		RealmID:  realmID,
		Username: activeUsername,
		Enabled:  true,
	}
	err = repo.CreateUser(ctx, activeUser, "correctpassword")
	require.NoError(t, err)

	disabledUser := &DBRealmUser{
		ID:       googleUuid.Must(googleUuid.NewV7()).String(),
		RealmID:  realmID,
		Username: disabledUsername,
		Enabled:  false,
	}
	err = repo.CreateUser(ctx, disabledUser, "password")
	require.NoError(t, err)

	tests := []struct {
		name        string
		realmID     string
		username    string
		password    string
		wantAuth    bool
		wantErrCode AuthErrorCode
	}{
		{
			name:        testSuccessfulAuthentication,
			realmID:     realmID,
			username:    activeUsername,
			password:    "correctpassword",
			wantAuth:    true,
			wantErrCode: AuthErrorNone,
		},
		{
			name:        testWrongPassword,
			realmID:     realmID,
			username:    activeUsername,
			password:    "wrongpassword",
			wantAuth:    false,
			wantErrCode: AuthErrorPasswordMismatch,
		},
		{
			name:        errMsgUserNotFound,
			realmID:     realmID,
			username:    testNonexistent,
			password:    googleUuid.Must(googleUuid.NewV7()).String(),
			wantAuth:    false,
			wantErrCode: AuthErrorUserNotFound,
		},
		{
			name:        testDisabledUser,
			realmID:     realmID,
			username:    disabledUsername,
			password:    googleUuid.Must(googleUuid.NewV7()).String(),
			wantAuth:    false,
			wantErrCode: AuthErrorUserDisabled,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := repo.Authenticate(ctx, tc.realmID, tc.username, tc.password)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, tc.wantAuth, result.Authenticated)
			require.Equal(t, tc.wantErrCode, result.ErrorCode)
		})
	}
}
