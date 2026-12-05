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

func TestAuthorizationRequestRepository_Create(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	request := &cryptoutilIdentityDomain.AuthorizationRequest{
		ID:                  googleUuid.Must(googleUuid.NewV7()),
		ClientID:            cryptoutilSharedMagic.TestClientID,
		RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
		ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
		Scope:               testOpenidProfileEmail,
		State:               "random-state",
		Nonce:               "random-nonce",
		CodeChallenge:       "challenge-hash",
		CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
		Code:                googleUuid.Must(googleUuid.NewV7()).String(),
		CreatedAt:           time.Now().UTC(),
		ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute),
		ConsentGranted:      false,
		Used:                false,
	}

	err := repo.Create(context.Background(), request)
	require.NoError(t, err)
	require.NotEqual(t, googleUuid.Nil, request.ID)

	retrieved, err := repo.GetByID(context.Background(), request.ID)
	require.NoError(t, err)
	require.Equal(t, request.ClientID, retrieved.ClientID)
	require.Equal(t, request.Code, retrieved.Code)
	require.Equal(t, request.CodeChallengeMethod, retrieved.CodeChallengeMethod)
}

func TestAuthorizationRequestRepository_GetByID(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	nonExistentID := googleUuid.Must(googleUuid.NewV7())
	_, err := repo.GetByID(context.Background(), nonExistentID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrAuthorizationRequestNotFound)
}

func TestAuthorizationRequestRepository_GetByCode(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	tests := []struct {
		name    string
		setup   func(*testing.T) string
		wantErr error
	}{
		{
			name: "authorization_request_found",
			setup: func(t *testing.T) string {
				t.Helper()

				request := &cryptoutilIdentityDomain.AuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					ClientID:            "client-123",
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					Code:                googleUuid.Must(googleUuid.NewV7()).String(),
					CreatedAt:           time.Now().UTC(),
					ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute),
				}
				err := repo.Create(context.Background(), request)
				require.NoError(t, err)

				return request.Code
			},
			wantErr: nil,
		},
		{
			name: "authorization_request_not_found",
			setup: func(t *testing.T) string {
				t.Helper()

				return "nonexistent-code"
			},
			wantErr: cryptoutilIdentityAppErr.ErrAuthorizationRequestNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			code := tc.setup(t)
			_, err := repo.GetByCode(context.Background(), code)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestAuthorizationRequestRepository_Update(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	request := &cryptoutilIdentityDomain.AuthorizationRequest{
		ID:                  googleUuid.Must(googleUuid.NewV7()),
		ClientID:            "client-456",
		RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
		ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
		CodeChallenge:       testChallenge,
		CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
		Code:                googleUuid.Must(googleUuid.NewV7()).String(),
		CreatedAt:           time.Now().UTC(),
		ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute),
		ConsentGranted:      false,
	}
	err := repo.Create(context.Background(), request)
	require.NoError(t, err)

	request.ConsentGranted = true
	request.Used = true
	err = repo.Update(context.Background(), request)
	require.NoError(t, err)

	retrieved, err := repo.GetByID(context.Background(), request.ID)
	require.NoError(t, err)
	require.True(t, retrieved.ConsentGranted.Bool())
	require.True(t, retrieved.Used.Bool())
}

func TestAuthorizationRequestRepository_Delete(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	request := &cryptoutilIdentityDomain.AuthorizationRequest{
		ID:                  googleUuid.Must(googleUuid.NewV7()),
		ClientID:            "client-789",
		RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
		ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
		CodeChallenge:       testChallenge,
		CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
		Code:                googleUuid.Must(googleUuid.NewV7()).String(),
		CreatedAt:           time.Now().UTC(),
		ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute),
	}
	err := repo.Create(context.Background(), request)
	require.NoError(t, err)

	err = repo.Delete(context.Background(), request.ID)
	require.NoError(t, err)

	_, err = repo.GetByID(context.Background(), request.ID)
	require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrAuthorizationRequestNotFound)
}

func TestAuthorizationRequestRepository_DeleteExpired(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthorizationRequestRepository(testDB.db)

	expiredIDs := make([]googleUuid.UUID, 0, test3)
	validIDs := make([]googleUuid.UUID, 0, 2)

	for range test3 {
		expiredRequest := &cryptoutilIdentityDomain.AuthorizationRequest{
			ID:                  googleUuid.Must(googleUuid.NewV7()),
			ClientID:            "client-expired",
			RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
			ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
			CodeChallenge:       testChallenge,
			CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
			Code:                googleUuid.Must(googleUuid.NewV7()).String(),
			CreatedAt:           time.Now().UTC().Add(-cryptoutilSharedMagic.MaxErrorDisplay * time.Minute),
			ExpiresAt:           time.Now().UTC().Add(-cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute), // Expired.
		}
		err := repo.Create(context.Background(), expiredRequest)
		require.NoError(t, err)

		expiredIDs = append(expiredIDs, expiredRequest.ID)
	}

	for range 2 {
		validRequest := &cryptoutilIdentityDomain.AuthorizationRequest{
			ID:                  googleUuid.Must(googleUuid.NewV7()),
			ClientID:            "client-valid",
			RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
			ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
			CodeChallenge:       testChallenge,
			CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
			Code:                googleUuid.Must(googleUuid.NewV7()).String(),
			CreatedAt:           time.Now().UTC(),
			ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute), // Not expired.
		}
		err := repo.Create(context.Background(), validRequest)
		require.NoError(t, err)

		validIDs = append(validIDs, validRequest.ID)
	}

	ownedIDs := append(expiredIDs, validIDs...)
	scopedRepo := NewAuthorizationRequestRepository(testDB.db.Where("id IN ?", ownedIDs))

	deletedCount, err := scopedRepo.DeleteExpired(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(test3), deletedCount)

	for _, id := range expiredIDs {
		_, err := repo.GetByID(context.Background(), id)
		require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrAuthorizationRequestNotFound)
	}

	for _, id := range validIDs {
		_, err := repo.GetByID(context.Background(), id)
		require.NoError(t, err)
	}
}
