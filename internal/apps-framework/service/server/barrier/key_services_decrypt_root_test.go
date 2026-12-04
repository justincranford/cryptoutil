// Copyright (c) 2025-2026 Justin Cranford.
//

package barrier_test

import (
	"context"
	"errors"
	"testing"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cryptoutilAppsFrameworkServiceServerBarrier "cryptoutil/internal/apps-framework/service/server/barrier"
	cryptoutilSharedCryptoJose "cryptoutil/internal/shared/crypto/jose"
)

func TestRootKeysService_DecryptKey_ErrorPaths(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	tests := []struct {
		name               string
		setupFunc          func(t *testing.T) (cryptoutilAppsFrameworkServiceServerBarrier.Transaction, *cryptoutilAppsFrameworkServiceServerBarrier.RootKeysService, []byte)
		expectedErrContain string
	}{
		{
			name: testCaseInvalidJWEFormat,
			setupFunc: func(t *testing.T) (cryptoutilAppsFrameworkServiceServerBarrier.Transaction, *cryptoutilAppsFrameworkServiceServerBarrier.RootKeysService, []byte) {
				telemetrySvc, err := newBarrierTestTelemetryService(t)
				require.NoError(t, err)

				jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
				require.NoError(t, err)

				db := createKeyServiceTestDB(t)

				repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
				require.NoError(t, err)
				t.Cleanup(func() { repo.Shutdown() })

				rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, testUnsealService)
				require.NoError(t, err)
				t.Cleanup(func() { rootKeysSvc.Shutdown() })

				var tx cryptoutilAppsFrameworkServiceServerBarrier.Transaction

				err = repo.WithTransaction(ctx, func(transaction cryptoutilAppsFrameworkServiceServerBarrier.Transaction) error {
					tx = transaction

					return nil
				})
				require.NoError(t, err)

				// Return invalid JWE format (not a valid JWE at all)
				invalidJWE := []byte("this is not a valid JWE format")

				return tx, rootKeysSvc, invalidJWE
			},
			expectedErrContain: testErrorFailedToParseEncryptedIntermediateKeyMessage,
		},
		{
			name: "corrupted_jwe_json",
			setupFunc: func(t *testing.T) (cryptoutilAppsFrameworkServiceServerBarrier.Transaction, *cryptoutilAppsFrameworkServiceServerBarrier.RootKeysService, []byte) {
				telemetrySvc, err := newBarrierTestTelemetryService(t)
				require.NoError(t, err)

				jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
				require.NoError(t, err)

				db := createKeyServiceTestDB(t)

				repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
				require.NoError(t, err)
				t.Cleanup(func() { repo.Shutdown() })

				rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, testUnsealService)
				require.NoError(t, err)
				t.Cleanup(func() { rootKeysSvc.Shutdown() })

				var tx cryptoutilAppsFrameworkServiceServerBarrier.Transaction

				err = repo.WithTransaction(ctx, func(transaction cryptoutilAppsFrameworkServiceServerBarrier.Transaction) error {
					tx = transaction

					return nil
				})
				require.NoError(t, err)

				// Return corrupted JSON (looks like JSON but invalid structure)
				corruptedJWE := []byte(`{"protected":"invalid","encrypted_key":"data","iv":"data","ciphertext":"data","tag":"data"}`)

				return tx, rootKeysSvc, corruptedJWE
			},
			expectedErrContain: testErrorFailedToParseEncryptedIntermediateKeyMessage,
		},
		{
			name: "nil_encrypted_bytes",
			setupFunc: func(t *testing.T) (cryptoutilAppsFrameworkServiceServerBarrier.Transaction, *cryptoutilAppsFrameworkServiceServerBarrier.RootKeysService, []byte) {
				telemetrySvc, err := newBarrierTestTelemetryService(t)
				require.NoError(t, err)

				jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
				require.NoError(t, err)

				db := createKeyServiceTestDB(t)

				repo, err := cryptoutilAppsFrameworkServiceServerBarrier.NewGormRepository(db)
				require.NoError(t, err)
				t.Cleanup(func() { repo.Shutdown() })

				rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, testUnsealService)
				require.NoError(t, err)
				t.Cleanup(func() { rootKeysSvc.Shutdown() })

				var tx cryptoutilAppsFrameworkServiceServerBarrier.Transaction

				err = repo.WithTransaction(ctx, func(transaction cryptoutilAppsFrameworkServiceServerBarrier.Transaction) error {
					tx = transaction

					return nil
				})
				require.NoError(t, err)

				// Return nil bytes
				return tx, rootKeysSvc, nil
			},
			expectedErrContain: testErrorFailedToParseEncryptedIntermediateKeyMessage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tx, service, encryptedBytes := tt.setupFunc(t)

			_, err := service.DecryptKey(tx, encryptedBytes)
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.expectedErrContain)
		})
	}
}

// TestRootKeysService_EncryptKey_GetLatestFails tests EncryptKey when GetRootKeyLatest fails.
func TestRootKeysService_EncryptKey_GetLatestFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	telemetrySvc, err := newBarrierTestTelemetryService(t)
	require.NoError(t, err)

	jwkGenSvc, err := newBarrierTestJWKGenService(t, telemetrySvc)
	require.NoError(t, err)

	repo := &latestRootErrorRepository{}
	rootKeysSvc, err := cryptoutilAppsFrameworkServiceServerBarrier.NewRootKeysService(telemetrySvc, jwkGenSvc, repo, testUnsealService)
	require.NoError(t, err)
	t.Cleanup(func() { rootKeysSvc.Shutdown() })

	// The injected repository reports no latest root key after service initialization.
	_, testKey, _, _, _, err := jwkGenSvc.GenerateJWEJWK(&cryptoutilSharedCryptoJose.EncA256GCM, &cryptoutilSharedCryptoJose.AlgA256KW)
	require.NoError(t, err)

	var encryptErr error

	err = repo.WithTransaction(ctx, func(tx cryptoutilAppsFrameworkServiceServerBarrier.Transaction) error {
		_, _, encryptErr = rootKeysSvc.EncryptKey(tx, testKey)

		return encryptErr
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to get encrypted root JWK latest from DB")
}

type latestRootErrorRepository struct{}

func (*latestRootErrorRepository) WithTransaction(ctx context.Context, fn func(cryptoutilAppsFrameworkServiceServerBarrier.Transaction) error) error {
	return fn(&latestRootErrorTransaction{ctx: ctx})
}

func (*latestRootErrorRepository) Shutdown() {}

type latestRootErrorTransaction struct {
	ctx context.Context
}

func (tx *latestRootErrorTransaction) Context() context.Context { return tx.ctx }

func (*latestRootErrorTransaction) GetRootKeyLatest() (*cryptoutilAppsFrameworkServiceServerBarrier.RootKey, error) {
	return nil, cryptoutilAppsFrameworkServiceServerBarrier.ErrNoRootKeyFound
}

func (*latestRootErrorTransaction) GetRootKey(*googleUuid.UUID) (*cryptoutilAppsFrameworkServiceServerBarrier.RootKey, error) {
	return nil, errors.New("root key not found")
}

func (*latestRootErrorTransaction) AddRootKey(*cryptoutilAppsFrameworkServiceServerBarrier.RootKey) error {
	return nil
}

func (*latestRootErrorTransaction) GetIntermediateKeyLatest() (*cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey, error) {
	return nil, cryptoutilAppsFrameworkServiceServerBarrier.ErrNoIntermediateKeyFound
}

func (*latestRootErrorTransaction) GetIntermediateKey(*googleUuid.UUID) (*cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey, error) {
	return nil, errors.New("intermediate key not found")
}

func (*latestRootErrorTransaction) AddIntermediateKey(*cryptoutilAppsFrameworkServiceServerBarrier.IntermediateKey) error {
	return nil
}

func (*latestRootErrorTransaction) GetContentKey(*googleUuid.UUID) (*cryptoutilAppsFrameworkServiceServerBarrier.ContentKey, error) {
	return nil, errors.New("content key not found")
}

func (*latestRootErrorTransaction) AddContentKey(*cryptoutilAppsFrameworkServiceServerBarrier.ContentKey) error {
	return nil
}

// TestIntermediateKeysService_DecryptKey_ErrorPaths tests error paths in intermediate key decryption.
