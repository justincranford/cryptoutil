// Copyright (c) 2025-2026 Justin Cranford.
//
//

package orm

import (
	"context"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cryptoutilIdentityAppErr "cryptoutil/internal/apps/identity/apperr"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
)

func TestTokenRepository_Create(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	token := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, token)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, token.ID)
	require.NoError(t, err)
	require.Equal(t, token.TokenValue, retrieved.TokenValue)
}

func TestTokenRepository_GetByID(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	tests := []struct {
		name    string
		id      googleUuid.UUID
		wantErr error
	}{
		{
			name:    testTokenNotFound,
			id:      googleUuid.Must(googleUuid.NewV7()),
			wantErr: cryptoutilIdentityAppErr.ErrTokenNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			token, err := repo.GetByID(ctx, tc.id)
			require.ErrorIs(t, err, tc.wantErr)
			require.Nil(t, token)
		})
	}
}

func TestTokenRepository_GetByTokenValue(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	testToken := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, testToken)
	require.NoError(t, err)

	tests := []struct {
		name       string
		tokenValue string
		wantErr    error
	}{
		{
			name:       "token found",
			tokenValue: testToken.TokenValue,
			wantErr:    nil,
		},
		{
			name:       testTokenNotFound,
			tokenValue: testNonexistent,
			wantErr:    cryptoutilIdentityAppErr.ErrTokenNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			token, err := repo.GetByTokenValue(ctx, tc.tokenValue)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, token)
			} else {
				require.NoError(t, err)
				require.NotNil(t, token)
				require.Equal(t, tc.tokenValue, token.TokenValue)
			}
		})
	}
}

func TestTokenRepository_Update(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	token := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, token)
	require.NoError(t, err)

	token.Scopes = []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile, cryptoutilSharedMagic.ClaimEmail}
	err = repo.Update(ctx, token)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, token.ID)
	require.NoError(t, err)
	require.Len(t, retrieved.Scopes, test3)
}

func TestTokenRepository_Delete(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	token := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, token)
	require.NoError(t, err)

	err = repo.Delete(ctx, token.ID)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, token.ID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrTokenNotFound)
	require.Nil(t, retrieved)
}

func TestTokenRepository_RevokeByID(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	token := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, token)
	require.NoError(t, err)

	err = repo.RevokeByID(ctx, token.ID)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(ctx, token.ID)
	require.NoError(t, err)
	require.True(t, retrieved.Revoked.Bool())
}

func TestTokenRepository_RevokeByTokenValue(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()

	token := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       googleUuid.Must(googleUuid.NewV7()),
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}

	err := repo.Create(ctx, token)
	require.NoError(t, err)

	err = repo.RevokeByTokenValue(ctx, token.TokenValue)
	require.NoError(t, err)

	retrieved, err := repo.GetByTokenValue(ctx, token.TokenValue)
	require.NoError(t, err)
	require.True(t, retrieved.Revoked.Bool())
}

func TestTokenRepository_List(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()
	clientID := googleUuid.Must(googleUuid.NewV7())

	for range cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries {
		token := &cryptoutilIdentityDomain.Token{
			ID:             googleUuid.Must(googleUuid.NewV7()),
			TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
			TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
			TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
			ClientID:       clientID,
			UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
			Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
			IssuedAt:       time.Now().UTC(),
			ExpiresAt:      time.Now().UTC().Add(time.Hour),
			Revoked:        false,
			RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
		}
		err := repo.Create(ctx, token)
		require.NoError(t, err)
	}

	scopedRepo := NewTokenRepository(testDB.db.Where("client_id = ?", clientID))
	tokens, err := scopedRepo.List(ctx, 0, test3)
	require.NoError(t, err)
	require.Len(t, tokens, test3)

	tokens, err = scopedRepo.List(ctx, test3, test3)
	require.NoError(t, err)
	require.Len(t, tokens, 2)
}

func TestTokenRepository_Count(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()
	clientID := googleUuid.Must(googleUuid.NewV7())

	for range cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries {
		token := &cryptoutilIdentityDomain.Token{
			ID:             googleUuid.Must(googleUuid.NewV7()),
			TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
			TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
			TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
			ClientID:       clientID,
			UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
			Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID, cryptoutilSharedMagic.ClaimProfile},
			IssuedAt:       time.Now().UTC(),
			ExpiresAt:      time.Now().UTC().Add(time.Hour),
			Revoked:        false,
			RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
		}
		err := repo.Create(ctx, token)
		require.NoError(t, err)
	}

	scopedRepo := NewTokenRepository(testDB.db.Where("client_id = ?", clientID))
	count, err := scopedRepo.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries), count)
}

func TestTokenRepository_DeleteExpired(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()
	clientID := googleUuid.Must(googleUuid.NewV7())

	// Create expired token.
	expiredToken := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       clientID,
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID},
		IssuedAt:       time.Now().UTC().Add(-2 * time.Hour),
		ExpiresAt:      time.Now().UTC().Add(-1 * time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}
	err := repo.Create(ctx, expiredToken)
	require.NoError(t, err)

	// Create valid token.
	validToken := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       clientID,
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID},
		IssuedAt:       time.Now().UTC(),
		ExpiresAt:      time.Now().UTC().Add(1 * time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}
	err = repo.Create(ctx, validToken)
	require.NoError(t, err)

	// Delete expired tokens.
	scopedRepo := NewTokenRepository(testDB.db.Where("client_id = ?", clientID))
	err = scopedRepo.DeleteExpired(ctx)
	require.NoError(t, err)

	// Expired token should be gone.
	_, err = repo.GetByID(ctx, expiredToken.ID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrTokenNotFound)

	// Valid token should still exist.
	_, err = repo.GetByID(ctx, validToken.ID)
	require.NoError(t, err)
}

func TestTokenRepository_DeleteExpiredBefore(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewTokenRepository(testDB.db)
	ctx := context.Background()
	clientID := googleUuid.Must(googleUuid.NewV7())

	// Create token expired 2 hours ago.
	token1 := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       clientID,
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID},
		IssuedAt:       time.Now().UTC().Add(-test3 * time.Hour),
		ExpiresAt:      time.Now().UTC().Add(-2 * time.Hour),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}
	err := repo.Create(ctx, token1)
	require.NoError(t, err)

	// Create token expired 30 minutes ago.
	token2 := &cryptoutilIdentityDomain.Token{
		ID:             googleUuid.Must(googleUuid.NewV7()),
		TokenValue:     googleUuid.Must(googleUuid.NewV7()).String(),
		TokenType:      cryptoutilIdentityDomain.TokenTypeAccess,
		TokenFormat:    cryptoutilIdentityDomain.TokenFormatUUID,
		ClientID:       clientID,
		UserID:         cryptoutilIdentityDomain.NullableUUID{UUID: googleUuid.Must(googleUuid.NewV7()), Valid: true},
		Scopes:         []string{cryptoutilSharedMagic.ScopeOpenID},
		IssuedAt:       time.Now().UTC().Add(-1 * time.Hour),
		ExpiresAt:      time.Now().UTC().Add(-cryptoutilSharedMagic.TLSTestEndEntityCertValidity30Days * time.Minute),
		Revoked:        false,
		RefreshTokenID: cryptoutilIdentityDomain.NullableUUID{Valid: false},
	}
	err = repo.Create(ctx, token2)
	require.NoError(t, err)

	// Delete tokens expired before 1 hour ago.
	cutoffTime := time.Now().UTC().Add(-1 * time.Hour)
	scopedRepo := NewTokenRepository(testDB.db.Where("client_id = ?", clientID))
	deletedCount, err := scopedRepo.DeleteExpiredBefore(ctx, cutoffTime)
	require.NoError(t, err)
	require.Equal(t, 1, deletedCount) // Only token1 deleted.

	// token1 should be gone.
	_, err = repo.GetByID(ctx, token1.ID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrTokenNotFound)

	// token2 should still exist.
	_, err = repo.GetByID(ctx, token2.ID)
	require.NoError(t, err)
}
