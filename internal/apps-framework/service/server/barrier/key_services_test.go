// Copyright (c) 2025-2026 Justin Cranford.
//

package barrier_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilUnsealKeysService "cryptoutil/internal/apps-framework/service/server/barrier/unsealkeysservice"
	cryptoutilAppsFrameworkTestDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilSharedCryptoJose "cryptoutil/internal/shared/crypto/jose"
	cryptoutilSharedTelemetry "cryptoutil/internal/shared/telemetry"
)

func createKeyServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := cryptoutilAppsFrameworkTestDB.NewInMemorySQLiteDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, createBarrierTables(sqlDB))

	return db
}

// TestNewRootKeysService_ValidationErrors tests constructor validation paths.
func TestNewRootKeysService_ValidationErrors(t *testing.T) {
	t.Parallel()

	// Create valid dependencies for testing.
	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	db := createKeyServiceTestDB(t)

	repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
	require.NoError(t, err)
	t.Cleanup(func() { repo.Shutdown() })

	unsealSvc := testUnsealService

	tests := []struct {
		name               string
		telemetryService   *cryptoutilSharedTelemetry.TelemetryService
		jwkGenService      *cryptoutilSharedCryptoJose.JWKGenService
		repository         cryptoutilAppsFrameworkServiceServerBarrier.Repository
		unsealKeysService  cryptoutilUnsealKeysService.UnsealKeysService
		expectedErrContain string
	}{
		{
			name:               testCaseNilTelemetryService,
			telemetryService:   nil,
			jwkGenService:      jwkGenSvc,
			repository:         repo,
			unsealKeysService:  unsealSvc,
			expectedErrContain: testErrorTelemetryServiceMustBeNonNil,
		},
		{
			name:               testCaseNilJWKGenService,
			telemetryService:   telemetrySvc,
			jwkGenService:      nil,
			repository:         repo,
			unsealKeysService:  unsealSvc,
			expectedErrContain: testErrorJWKGenServiceMustBeNonNil,
		},
		{
			name:               testCaseNilRepository,
			telemetryService:   telemetrySvc,
			jwkGenService:      jwkGenSvc,
			repository:         nil,
			unsealKeysService:  unsealSvc,
			expectedErrContain: testErrorRepositoryMustBeNonNil,
		},
		{
			name:               testCaseNilUnsealKeysService,
			telemetryService:   telemetrySvc,
			jwkGenService:      jwkGenSvc,
			repository:         repo,
			unsealKeysService:  nil,
			expectedErrContain: testErrorUnsealKeysServiceMustBeNonNil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(
				tt.telemetryService,
				tt.jwkGenService,
				tt.repository,
				tt.unsealKeysService,
			)
			require.Error(t, err)
			require.Nil(t, service)
			require.Contains(t, err.Error(), tt.expectedErrContain)
		})
	}
}

// TestNewIntermediateKeysService_ValidationErrors tests constructor validation paths.
func TestNewIntermediateKeysService_ValidationErrors(t *testing.T) {
	t.Parallel()

	// Create valid dependencies for testing.
	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	db := createKeyServiceTestDB(t)

	repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
	require.NoError(t, err)
	t.Cleanup(func() { repo.Shutdown() })

	unsealSvc := testUnsealService

	// Create a valid root keys service for testing.
	rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, unsealSvc)
	require.NoError(t, err)
	t.Cleanup(func() { rootKeysSvc.Shutdown() })

	tests := []struct {
		name               string
		telemetryService   *cryptoutilSharedTelemetry.TelemetryService
		jwkGenService      *cryptoutilSharedCryptoJose.JWKGenService
		repository         cryptoutilAppsFrameworkServiceServerBarrier.Repository
		rootKeysService    *cryptoutilAppsFrameworkServiceServerBarrier.RootKeysService
		expectedErrContain string
	}{
		{
			name:               testCaseNilTelemetryService,
			telemetryService:   nil,
			jwkGenService:      jwkGenSvc,
			repository:         repo,
			rootKeysService:    rootKeysSvc,
			expectedErrContain: testErrorTelemetryServiceMustBeNonNil,
		},
		{
			name:               testCaseNilJWKGenService,
			telemetryService:   telemetrySvc,
			jwkGenService:      nil,
			repository:         repo,
			rootKeysService:    rootKeysSvc,
			expectedErrContain: testErrorJWKGenServiceMustBeNonNil,
		},
		{
			name:               testCaseNilRepository,
			telemetryService:   telemetrySvc,
			jwkGenService:      jwkGenSvc,
			repository:         nil,
			rootKeysService:    rootKeysSvc,
			expectedErrContain: testErrorRepositoryMustBeNonNil,
		},
		{
			name:               "nil root keys service",
			telemetryService:   telemetrySvc,
			jwkGenService:      jwkGenSvc,
			repository:         repo,
			rootKeysService:    nil,
			expectedErrContain: "rootKeysService must be non-nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service, err := cryptoutilAppsFrameworkServiceServerBarrier.NewIntermediateKeysService(
				tt.telemetryService,
				tt.jwkGenService,
				tt.repository,
				tt.rootKeysService,
			)
			require.Error(t, err)
			require.Nil(t, service)
			require.Contains(t, err.Error(), tt.expectedErrContain)
		})
	}
}

// TestNewContentKeysService_ValidationErrors tests constructor validation paths.
func TestNewContentKeysService_ValidationErrors(t *testing.T) {
	t.Parallel()

	// Create valid dependencies for testing.
	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	db := createKeyServiceTestDB(t)

	repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
	require.NoError(t, err)
	t.Cleanup(func() { repo.Shutdown() })

	unsealSvc := testUnsealService

	// Create valid root and intermediate keys services for testing.
	rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, unsealSvc)
	require.NoError(t, err)
	t.Cleanup(func() { rootKeysSvc.Shutdown() })

	intermediateKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewIntermediateKeysService(telemetrySvc, jwkGenSvc, repo, rootKeysSvc)
	require.NoError(t, err)
	t.Cleanup(func() { intermediateKeysSvc.Shutdown() })

	tests := []struct {
		name                    string
		telemetryService        *cryptoutilSharedTelemetry.TelemetryService
		jwkGenService           *cryptoutilSharedCryptoJose.JWKGenService
		repository              cryptoutilAppsFrameworkServiceServerBarrier.Repository
		intermediateKeysService *cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKeysService
		expectedErrContain      string
	}{
		{
			name:                    testCaseNilTelemetryService,
			telemetryService:        nil,
			jwkGenService:           jwkGenSvc,
			repository:              repo,
			intermediateKeysService: intermediateKeysSvc,
			expectedErrContain:      testErrorTelemetryServiceMustBeNonNil,
		},
		{
			name:                    testCaseNilJWKGenService,
			telemetryService:        telemetrySvc,
			jwkGenService:           nil,
			repository:              repo,
			intermediateKeysService: intermediateKeysSvc,
			expectedErrContain:      testErrorJWKGenServiceMustBeNonNil,
		},
		{
			name:                    testCaseNilRepository,
			telemetryService:        telemetrySvc,
			jwkGenService:           jwkGenSvc,
			repository:              nil,
			intermediateKeysService: intermediateKeysSvc,
			expectedErrContain:      testErrorRepositoryMustBeNonNil,
		},
		{
			name:                    "nil intermediate keys service",
			telemetryService:        telemetrySvc,
			jwkGenService:           jwkGenSvc,
			repository:              repo,
			intermediateKeysService: nil,
			expectedErrContain:      "intermediateKeysService must be non-nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service, err := cryptoutilAppsFrameworkServiceServerBarrier.NewContentKeysService(
				tt.telemetryService,
				tt.jwkGenService,
				tt.repository,
				tt.intermediateKeysService,
			)
			require.Error(t, err)
			require.Nil(t, service)
			require.Contains(t, err.Error(), tt.expectedErrContain)
		})
	}
}

// TestRootKeysService_Shutdown tests shutdown behavior.
func TestRootKeysService_Shutdown(t *testing.T) {
	t.Parallel()

	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	db := createKeyServiceTestDB(t)

	repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
	require.NoError(t, err)
	t.Cleanup(func() { repo.Shutdown() })

	unsealSvc := testUnsealService

	service, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, unsealSvc)
	require.NoError(t, err)

	// Shutdown should not panic and can be called multiple times.
	service.Shutdown()
	service.Shutdown()
}

// TestIntermediateKeysService_Shutdown tests shutdown behavior.
func TestIntermediateKeysService_Shutdown(t *testing.T) {
	t.Parallel()

	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	db := createKeyServiceTestDB(t)

	repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
	require.NoError(t, err)
	t.Cleanup(func() { repo.Shutdown() })

	unsealSvc := testUnsealService

	rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, unsealSvc)
	require.NoError(t, err)
	t.Cleanup(func() { rootKeysSvc.Shutdown() })

	service, err := cryptoutilAppsFrameworkServiceServerBarrier.NewIntermediateKeysService(telemetrySvc, jwkGenSvc, repo, rootKeysSvc)
	require.NoError(t, err)

	// Shutdown should not panic and can be called multiple times.
	service.Shutdown()
	service.Shutdown()
}

// TestContentKeysService_Shutdown tests shutdown behavior.
