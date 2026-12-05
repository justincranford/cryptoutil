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

const updatedDescription = "Updated description"

func TestAuthFlowRepository_Create(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name      string
		setup     func() *cryptoutilIdentityDomain.AuthFlow
		wantError bool
	}{
		{
			name: "successful_creation",
			setup: func() *cryptoutilIdentityDomain.AuthFlow {
				return &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
			},
			wantError: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flow := tc.setup()
			err := repo.Create(context.Background(), flow)

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.NotEqual(t, googleUuid.Nil, flow.ID)

				retrieved, err := repo.GetByID(context.Background(), flow.ID)
				require.NoError(t, err)
				require.Equal(t, flow.ID, retrieved.ID)
				require.Equal(t, flow.Name, retrieved.Name)
			}
		})
	}
}

func TestAuthFlowRepository_GetByID(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name      string
		setup     func(*testing.T) googleUuid.UUID
		wantError error
	}{
		{
			name: testAuthFlowFound,
			setup: func(t *testing.T) googleUuid.UUID {
				t.Helper()

				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))

				return flow.ID
			},
			wantError: nil,
		},
		{
			name: testAuthFlowNotFound,
			setup: func(t *testing.T) googleUuid.UUID {
				t.Helper()

				return googleUuid.Must(googleUuid.NewV7())
			},
			wantError: cryptoutilIdentityAppErr.ErrAuthFlowNotFound,
		},
		{
			name: "database_error_invalid_uuid",
			setup: func(t *testing.T) googleUuid.UUID {
				t.Helper()

				return googleUuid.Nil
			},
			wantError: cryptoutilIdentityAppErr.ErrAuthFlowNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flowID := tc.setup(t)
			flow, err := repo.GetByID(context.Background(), flowID)

			if tc.wantError != nil {
				require.ErrorIs(t, err, tc.wantError)
				require.Nil(t, flow)
			} else {
				require.NoError(t, err)
				require.NotNil(t, flow)
				require.Equal(t, flowID, flow.ID)
			}
		})
	}
}

func TestAuthFlowRepository_GetByName(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name    string
		setup   func(*testing.T) string
		wantErr error
	}{
		{
			name: testAuthFlowFound,
			setup: func(t *testing.T) string {
				t.Helper()

				flowName := googleUuid.Must(googleUuid.NewV7()).String()
				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        flowName,
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))

				return flow.Name
			},
			wantErr: nil,
		},
		{
			name: testAuthFlowNotFound,
			setup: func(t *testing.T) string {
				t.Helper()

				return "nonexistent_flow"
			},
			wantErr: cryptoutilIdentityAppErr.ErrAuthFlowNotFound,
		},
		{
			name: "database_error_empty_name",
			setup: func(t *testing.T) string {
				t.Helper()

				return ""
			},
			wantErr: cryptoutilIdentityAppErr.ErrAuthFlowNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flowName := tc.setup(t)
			flow, err := repo.GetByName(context.Background(), flowName)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, flow)
			} else {
				require.NoError(t, err)
				require.NotNil(t, flow)
				require.Equal(t, flowName, flow.Name)
			}
		})
	}
}

func TestAuthFlowRepository_Update(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name      string
		setup     func(*testing.T) *cryptoutilIdentityDomain.AuthFlow
		modify    func(*cryptoutilIdentityDomain.AuthFlow)
		verify    func(*testing.T, *cryptoutilIdentityDomain.AuthFlow)
		wantError bool
	}{
		{
			name: "successful update",
			setup: func(t *testing.T) *cryptoutilIdentityDomain.AuthFlow {
				t.Helper()

				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))

				return flow
			},
			modify: func(flow *cryptoutilIdentityDomain.AuthFlow) {
				flow.Description = updatedDescription
				flow.RequireConsent = true
			},
			verify: func(t *testing.T, flow *cryptoutilIdentityDomain.AuthFlow) {
				t.Helper()
				require.Equal(t, updatedDescription, flow.Description)
				require.True(t, flow.RequireConsent)
			},
			wantError: false,
		},
		{
			name: "update_with_invalid_id",
			setup: func(t *testing.T) *cryptoutilIdentityDomain.AuthFlow {
				t.Helper()

				return &cryptoutilIdentityDomain.AuthFlow{
					ID:          googleUuid.Nil,
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
			},
			modify: func(flow *cryptoutilIdentityDomain.AuthFlow) {
				flow.Description = "Should not persist"
			},
			verify:    func(_ *testing.T, _ *cryptoutilIdentityDomain.AuthFlow) {},
			wantError: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flow := tc.setup(t)
			tc.modify(flow)

			err := repo.Update(context.Background(), flow)

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)

				if flow.ID != googleUuid.Nil {
					retrieved, err := repo.GetByID(context.Background(), flow.ID)
					require.NoError(t, err)
					tc.verify(t, retrieved)
				}
			}
		})
	}
}

func TestAuthFlowRepository_Delete(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name      string
		setup     func(*testing.T) googleUuid.UUID
		wantError bool
	}{
		{
			name: "successful deletion",
			setup: func(t *testing.T) googleUuid.UUID {
				t.Helper()

				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))

				return flow.ID
			},
			wantError: false,
		},
		{
			name: "delete_nonexistent_flow",
			setup: func(t *testing.T) googleUuid.UUID {
				t.Helper()

				return googleUuid.Must(googleUuid.NewV7())
			},
			wantError: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flowID := tc.setup(t)
			err := repo.Delete(context.Background(), flowID)

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)

				_, err := repo.GetByID(context.Background(), flowID)
				require.ErrorIs(t, err, cryptoutilIdentityAppErr.ErrAuthFlowNotFound)
			}
		})
	}
}

func TestAuthFlowRepository_List(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name       string
		setupCount int
		offset     int
		limit      int
		expectMin  int
		wantError  bool
	}{
		{
			name:       "list first page",
			setupCount: cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries,
			offset:     0,
			limit:      test3,
			expectMin:  test3,
			wantError:  false,
		},
		{
			name:       "list with offset",
			setupCount: cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries,
			offset:     test3,
			limit:      test3,
			expectMin:  2,
			wantError:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var flowIDs []googleUuid.UUID

			for i := 0; i < tc.setupCount; i++ {
				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))
				flowIDs = append(flowIDs, flow.ID)
			}

			scopedRepo := NewAuthFlowRepository(testDB.db.Where("id IN ?", flowIDs))
			flows, err := scopedRepo.List(context.Background(), tc.offset, tc.limit)

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Len(t, flows, tc.expectMin)
			}
		})
	}
}

func TestAuthFlowRepository_Count(t *testing.T) {
	t.Parallel()

	testDB := setupTestDB(t)
	repo := NewAuthFlowRepository(testDB.db)

	tests := []struct {
		name       string
		setupCount int
		expectMin  int64
		wantError  bool
	}{
		{
			name:       "zero count",
			setupCount: 0,
			expectMin:  0,
			wantError:  false,
		},
		{
			name:       "multiple items",
			setupCount: cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries,
			expectMin:  cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries,
			wantError:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var flowIDs []googleUuid.UUID

			for i := 0; i < tc.setupCount; i++ {
				flow := &cryptoutilIdentityDomain.AuthFlow{
					Name:        googleUuid.Must(googleUuid.NewV7()).String(),
					FlowType:    cryptoutilIdentityDomain.AuthFlowTypeAuthorizationCode,
					RequirePKCE: true,
					Enabled:     true,
				}
				require.NoError(t, repo.Create(context.Background(), flow))
				flowIDs = append(flowIDs, flow.ID)
			}

			scopedRepo := NewAuthFlowRepository(testDB.db.Where("id IN ?", flowIDs))
			count, err := scopedRepo.Count(context.Background())

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expectMin, count)
			}
		})
	}
}
