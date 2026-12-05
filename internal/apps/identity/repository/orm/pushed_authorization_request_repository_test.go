// Copyright (c) 2025-2026 Justin Cranford.
//
//

package orm_test

import (
	"context"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cryptoutilIdentityAppErr "cryptoutil/internal/apps/identity/apperr"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilIdentityORM "cryptoutil/internal/apps/identity/repository/orm"
)

// TestPushedAuthorizationRequestRepository_Create tests all Create paths.
func TestPushedAuthorizationRequestRepository_Create(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setupPAR  func() *cryptoutilIdentityDomain.PushedAuthorizationRequest
		expectErr bool
	}{
		{
			name: testSuccessfulCreate,
			setupPAR: func() *cryptoutilIdentityDomain.PushedAuthorizationRequest {
				return &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					Scope:               testOpenidProfile,
					State:               "state123",
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           time.Now().UTC(),
				}
			},
			expectErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := setupPARTestDB(t)
			repo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db)

			par := tt.setupPAR()
			err := repo.Create(ctx, par)

			if tt.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestPushedAuthorizationRequestRepository_GetByRequestURI tests all GetByRequestURI paths.
func TestPushedAuthorizationRequestRepository_GetByRequestURI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		expectErr   error
		expectFound bool
	}{
		{
			name:        testFound,
			expectErr:   nil,
			expectFound: true,
		},
		{
			name:        testNotFound,
			expectErr:   cryptoutilIdentityAppErr.ErrPushedAuthorizationRequestNotFound,
			expectFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := setupPARTestDB(t)
			repo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db)

			suffix := googleUuid.Must(googleUuid.NewV7()).String()
			queryURI := testUrnIetfParamsOAuthRequestURIFound + ":" + suffix

			requestURI := queryURI
			if !tt.expectFound {
				queryURI = testUrnIetfParamsOAuthRequestURINotfound + ":" + suffix
				requestURI = "urn:ietf:params:oauth:request_uri:different:" + suffix
			}

			par := &cryptoutilIdentityDomain.PushedAuthorizationRequest{
				ID:                  googleUuid.Must(googleUuid.NewV7()),
				RequestURI:          requestURI,
				ClientID:            googleUuid.Must(googleUuid.NewV7()),
				ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
				RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
				CodeChallenge:       testChallenge,
				CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
				ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
				CreatedAt:           time.Now().UTC(),
			}
			require.NoError(t, repo.Create(ctx, par))

			result, err := repo.GetByRequestURI(ctx, queryURI)

			if tt.expectErr != nil {
				require.ErrorIs(t, err, tt.expectErr)
			} else {
				require.NoError(t, err)
			}

			if tt.expectFound {
				require.NotNil(t, result)
				require.Equal(t, queryURI, result.RequestURI)
			} else {
				require.Nil(t, result)
			}
		})
	}
}

// TestPushedAuthorizationRequestRepository_GetByID tests all GetByID paths.
func TestPushedAuthorizationRequestRepository_GetByID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setupPAR  func() *cryptoutilIdentityDomain.PushedAuthorizationRequest
		queryID   func(*cryptoutilIdentityDomain.PushedAuthorizationRequest) googleUuid.UUID
		expectErr error
	}{
		{
			name: testFound,
			setupPAR: func() *cryptoutilIdentityDomain.PushedAuthorizationRequest {
				return &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           time.Now().UTC(),
				}
			},
			queryID: func(par *cryptoutilIdentityDomain.PushedAuthorizationRequest) googleUuid.UUID {
				return par.ID
			},
			expectErr: nil,
		},
		{
			name: testNotFound,
			setupPAR: func() *cryptoutilIdentityDomain.PushedAuthorizationRequest {
				return &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURINotfound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           time.Now().UTC(),
				}
			},
			queryID: func(_ *cryptoutilIdentityDomain.PushedAuthorizationRequest) googleUuid.UUID {
				return googleUuid.Must(googleUuid.NewV7())
			},
			expectErr: cryptoutilIdentityAppErr.ErrPushedAuthorizationRequestNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := setupPARTestDB(t)
			repo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db)

			par := tt.setupPAR()
			require.NoError(t, repo.Create(ctx, par))

			result, err := repo.GetByID(ctx, tt.queryID(par))

			if tt.expectErr != nil {
				require.ErrorIs(t, err, tt.expectErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, par.ID, result.ID)
			}
		})
	}
}

// TestPushedAuthorizationRequestRepository_Update tests Update paths.
func TestPushedAuthorizationRequestRepository_Update(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setupPAR  func() *cryptoutilIdentityDomain.PushedAuthorizationRequest
		modifyPAR func(*cryptoutilIdentityDomain.PushedAuthorizationRequest)
	}{
		{
			name: testMarkAsUsed,
			setupPAR: func() *cryptoutilIdentityDomain.PushedAuthorizationRequest {
				return &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					Used:                false,
					ExpiresAt:           time.Now().UTC().Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           time.Now().UTC(),
				}
			},
			modifyPAR: func(par *cryptoutilIdentityDomain.PushedAuthorizationRequest) {
				par.MarkAsUsed()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := setupPARTestDB(t)
			repo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db)

			par := tt.setupPAR()
			require.NoError(t, repo.Create(ctx, par))
			require.False(t, par.Used)

			tt.modifyPAR(par)
			require.NoError(t, repo.Update(ctx, par))

			retrieved, err := repo.GetByID(ctx, par.ID)
			require.NoError(t, err)
			require.True(t, retrieved.Used)
			require.NotNil(t, retrieved.UsedAt)
		})
	}
}

// TestPushedAuthorizationRequestRepository_DeleteExpired tests DeleteExpired paths.
func TestPushedAuthorizationRequestRepository_DeleteExpired(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		setupPARs      func() []*cryptoutilIdentityDomain.PushedAuthorizationRequest
		expectedCount  int64
		remainingCount int
	}{
		{
			name: "DeleteExpiredPARs",
			setupPARs: func() []*cryptoutilIdentityDomain.PushedAuthorizationRequest {
				now := time.Now().UTC()
				expired1 := &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           now.Add(-cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Minute),
					CreatedAt:           now.Add(-cryptoutilSharedMagic.MaxErrorDisplay * time.Minute),
				}
				expired2 := &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           now.Add(-cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries * time.Minute),
					CreatedAt:           now.Add(-15 * time.Minute),
				}
				valid := &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           now.Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           now,
				}

				return []*cryptoutilIdentityDomain.PushedAuthorizationRequest{expired1, expired2, valid}
			},
			expectedCount:  2,
			remainingCount: 1,
		},
		{
			name: "NoExpiredPARs",
			setupPARs: func() []*cryptoutilIdentityDomain.PushedAuthorizationRequest {
				now := time.Now().UTC()
				valid := &cryptoutilIdentityDomain.PushedAuthorizationRequest{
					ID:                  googleUuid.Must(googleUuid.NewV7()),
					RequestURI:          testUrnIetfParamsOAuthRequestURIFound + ":" + googleUuid.Must(googleUuid.NewV7()).String(),
					ClientID:            googleUuid.Must(googleUuid.NewV7()),
					ResponseType:        cryptoutilSharedMagic.ResponseTypeCode,
					RedirectURI:         cryptoutilSharedMagic.TestRedirectURI,
					CodeChallenge:       testChallenge,
					CodeChallengeMethod: cryptoutilSharedMagic.PKCEMethodS256,
					ExpiresAt:           now.Add(cryptoutilSharedMagic.StrictCertificateMaxAgeDays * time.Second),
					CreatedAt:           now,
				}

				return []*cryptoutilIdentityDomain.PushedAuthorizationRequest{valid}
			},
			expectedCount:  0,
			remainingCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := setupPARTestDB(t)
			repo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db)

			pars := tt.setupPARs()

			t.Cleanup(func() {
				for _, par := range pars {
					require.NoError(t, db.Unscoped().Delete(&cryptoutilIdentityDomain.PushedAuthorizationRequest{}, "id = ?", par.ID).Error)
				}
			})

			var ids []googleUuid.UUID

			for _, par := range pars {
				require.NoError(t, repo.Create(ctx, par))
				ids = append(ids, par.ID)
			}

			scopedRepo := cryptoutilIdentityORM.NewPushedAuthorizationRequestRepository(db.Where("id IN ?", ids))
			count, err := scopedRepo.DeleteExpired(ctx)
			require.NoError(t, err)
			require.Equal(t, tt.expectedCount, count)

			// Verify remaining count.
			var remaining []cryptoutilIdentityDomain.PushedAuthorizationRequest

			require.NoError(t, db.Where("id IN ?", ids).Find(&remaining).Error)
			require.Len(t, remaining, tt.remainingCount)
		})
	}
}

// setupPARTestDB creates an in-memory SQLite database for testing (CGO-free).
func setupPARTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	return cryptoutilIdentityORM.ExportedTestDB()
}
