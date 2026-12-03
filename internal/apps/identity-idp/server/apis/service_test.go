// Copyright (c) 2025-2026 Justin Cranford.
package apis

import (
	"context"
	"reflect"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityIssuer "cryptoutil/internal/apps/identity/issuer"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
)

func TestNewService(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dbConfig := &cryptoutilIdentityConfig.DatabaseConfig{
		Type: cryptoutilSharedMagic.TestDatabaseSQLite,
		DSN:  cryptoutilSharedMagic.SQLiteInMemoryDSN,
	}

	config := &cryptoutilIdentityConfig.Config{}
	repoFactory, err := cryptoutilIdentityRepository.NewRepositoryFactory(ctx, dbConfig)
	require.NoError(t, err)

	defer func() {
		_ = repoFactory.Close() //nolint:errcheck // Test cleanup
	}()

	tokenSvc := &cryptoutilIdentityIssuer.TokenService{}

	service := NewService(config, repoFactory, tokenSvc)

	require.NotNil(t, service)
	require.NotNil(t, service.config)
	require.NotNil(t, service.repoFactory)
	require.NotNil(t, service.tokenSvc)
	require.NotNil(t, service.authProfiles)
	require.NotNil(t, service.templates)
	require.Equal(
		t,
		reflect.ValueOf(GenerateClientSecret).Pointer(),
		reflect.ValueOf(service.generateClientSecretFn).Pointer(),
	)
}
