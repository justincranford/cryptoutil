// Copyright (c) 2025-2026 Justin Cranford.
package userauth

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilSharedCryptoHash "cryptoutil/internal/shared/crypto/hash"
	cryptoutilSharedCryptoPassword "cryptoutil/internal/shared/crypto/password"
)

func TestNewUsernamePasswordAuthenticator_ProductionHashingWiring(t *testing.T) {
	t.Parallel()

	authenticator := NewUsernamePasswordAuthenticator(nil, nil, nil, nil, false)

	require.Equal(
		t,
		reflect.ValueOf(cryptoutilSharedCryptoHash.HashLowEntropyNonDeterministic).Pointer(),
		reflect.ValueOf(authenticator.hashPasswordFn).Pointer(),
	)
	require.Equal(
		t,
		reflect.ValueOf(cryptoutilSharedCryptoPassword.VerifyPassword).Pointer(),
		reflect.ValueOf(authenticator.verifyPasswordFn).Pointer(),
	)
}

func TestNewUsernamePasswordAuthenticatorWithPasswordHashing_RejectNilFunctions(t *testing.T) {
	t.Parallel()

	validHash := func(string) (string, error) { return "", nil }
	validVerify := func(string, string) (bool, bool, error) { return false, false, nil }
	tests := []struct {
		name        string
		hashFn      func(string) (string, error)
		verifyFn    func(string, string) (bool, bool, error)
		wantErrText string
	}{
		{name: "missing hash", verifyFn: validVerify, wantErrText: "password hash function is nil"},
		{name: "missing verify", hashFn: validHash, wantErrText: "password verify function is nil"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			authenticator, err := NewUsernamePasswordAuthenticatorWithPasswordHashing(
				nil,
				nil,
				nil,
				nil,
				false,
				tc.hashFn,
				tc.verifyFn,
			)

			require.Nil(t, authenticator)
			require.ErrorContains(t, err, tc.wantErrText)
		})
	}
}
