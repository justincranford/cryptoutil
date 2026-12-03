// Copyright (c) 2025-2026 Justin Cranford.
package apis

import (
	"context"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
	cryptoutilSharedCryptoHash "cryptoutil/internal/shared/crypto/hash"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

func TestNewService_ProductionClientSecretHashingWiring(t *testing.T) {
	t.Parallel()

	repoFactory, err := cryptoutilIdentityRepository.NewRepositoryFactory(context.Background(), &cryptoutilIdentityConfig.DatabaseConfig{
		Type:        cryptoutilSharedMagic.TestDatabaseSQLite,
		DSN:         cryptoutilSharedMagic.SQLiteMemoryPlaceholder,
		AutoMigrate: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, repoFactory.Close())
	})

	config := &cryptoutilIdentityConfig.Config{
		Tokens: &cryptoutilIdentityConfig.TokenConfig{
			Issuer: cryptoutilSharedMagic.HostnameLocalhost,
		},
	}
	service := NewService(config, repoFactory, nil)

	require.Equal(
		t,
		reflect.ValueOf(cryptoutilSharedCryptoHash.HashLowEntropyNonDeterministic).Pointer(),
		reflect.ValueOf(service.hashClientSecretFn).Pointer(),
	)
}
