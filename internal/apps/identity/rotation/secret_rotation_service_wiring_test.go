// Copyright (c) 2025-2026 Justin Cranford.
package rotation

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
	cryptoutilSharedCryptoHash "cryptoutil/internal/shared/crypto/hash"
)

func TestNewSecretRotationService_ProductionHashingWiring(t *testing.T) {
	t.Parallel()

	service := NewSecretRotationService(nil)

	require.Equal(
		t,
		reflect.ValueOf(cryptoutilSharedCryptoHash.HashLowEntropyNonDeterministic).Pointer(),
		reflect.ValueOf(service.hashSecretFn).Pointer(),
	)
	require.Equal(
		t,
		reflect.ValueOf(cryptoutilSharedCryptoDigests.VerifyClientSecret).Pointer(),
		reflect.ValueOf(service.verifySecretFn).Pointer(),
	)
}

func TestNewSecretRotationServiceWithHashing_RejectNilFunctions(t *testing.T) {
	t.Parallel()

	validHash := func(string) (string, error) { return "", nil }
	validVerify := func(string, string) (bool, error) { return false, nil }
	tests := []struct {
		name        string
		hashFn      func(string) (string, error)
		verifyFn    func(string, string) (bool, error)
		wantErrText string
	}{
		{name: "missing hash", verifyFn: validVerify, wantErrText: "secret hash function is nil"},
		{name: "missing verify", hashFn: validHash, wantErrText: "secret verify function is nil"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service, err := NewSecretRotationServiceWithHashing(nil, tc.hashFn, tc.verifyFn)

			require.Nil(t, service)
			require.ErrorContains(t, err, tc.wantErrText)
		})
	}
}
