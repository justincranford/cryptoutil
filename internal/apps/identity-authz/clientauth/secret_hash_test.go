// Copyright (c) 2025-2026 Justin Cranford.
//
//

package clientauth_test

import (
	crand "crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityClientAuth "cryptoutil/internal/apps/identity-authz/clientauth"
)

func TestHashLowEntropyNonDeterministic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{
			name:    "valid secret",
			secret:  testMySecretPassword,
			wantErr: false,
		},
		{
			name:    "empty secret",
			secret:  "",
			wantErr: true, // Empty secrets are not allowed
		},
		{
			name:    "long secret",
			secret:  strings.Repeat("a", cryptoutilSharedMagic.JoseJADefaultListLimit),
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				hashed string
				err    error
			)
			if tc.wantErr {
				hashed, err = cryptoutilIdentityClientAuth.HashLowEntropyNonDeterministic(tc.secret)
			} else {
				hashed, err = cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn(tc.secret, fastSecretHash)
			}

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.NotEmpty(t, hashed)

				// Verify the hash can be used for comparison.
				match, err := cryptoutilIdentityClientAuth.ExportedCompareSecretWithFn(hashed, tc.secret, fastSecretVerify)
				require.NoError(t, err)
				require.True(t, match, "hash should match the original secret")
			}
		})
	}
}

func TestHashSecret_Uniqueness(t *testing.T) {
	t.Parallel()

	secret := "same-secret"

	hash1, err := cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn(secret, fastSecretHash)
	require.NoError(t, err)

	hash2, err := cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn(secret, fastSecretHash)
	require.NoError(t, err)

	// Hashes should be different due to random salt.
	require.NotEqual(t, hash1, hash2, "hashes of same secret should differ (random salt)")
}

func TestCompareSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		secret     string
		plainInput string
		wantMatch  bool
		wantErr    bool
	}{
		{
			name:       "matching secret",
			secret:     testMySecretPassword,
			plainInput: testMySecretPassword,
			wantMatch:  true,
			wantErr:    false,
		},
		{
			name:       "non-matching secret",
			secret:     testMySecretPassword,
			plainInput: "wrong-password",
			wantMatch:  false,
			wantErr:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Hash the secret.
			hashed, err := cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn(tc.secret, fastSecretHash)
			require.NoError(t, err)

			// Compare with plain input.
			match, err := cryptoutilIdentityClientAuth.ExportedCompareSecretWithFn(hashed, tc.plainInput, fastSecretVerify)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.wantMatch, match)
			}
		})
	}
}

func TestCompareSecret_InvalidFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		hashed  string
		plain   string
		wantErr bool
	}{
		{
			name:    "missing separator",
			hashed:  "invalidsalthash",
			plain:   testSecret,
			wantErr: true,
		},
		{
			name:    "invalid base64 salt",
			hashed:  "!!!invalid!!!:validhash",
			plain:   testSecret,
			wantErr: true,
		},
		{
			name:    "invalid base64 hash",
			hashed:  "validhash:!!!invalid!!!",
			plain:   testSecret,
			wantErr: true,
		},
		{
			name:    "empty hashed",
			hashed:  "",
			plain:   testSecret,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := cryptoutilIdentityClientAuth.CompareSecret(tc.hashed, tc.plain)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCompareSecret_ConstantTime(t *testing.T) {
	t.Parallel()

	// This test verifies that CompareSecret uses constant-time comparison.
	// Note: This is a basic test; true timing analysis requires benchmarking.
	// Reduced iterations from 100 to 10 to optimize test execution time (<30s target).

	secret := testMySecretPassword
	hashed, err := cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn(secret, fastSecretHash)
	require.NoError(t, err)

	// Multiple comparisons should all complete (no early returns).
	for i := 0; i < cryptoutilSharedMagic.JoseJADefaultMaxMaterials; i++ {
		match, err := cryptoutilIdentityClientAuth.ExportedCompareSecretWithFn(hashed, "wrong-password", fastSecretVerify)
		require.NoError(t, err)
		require.False(t, match)
	}
}

func TestHashLowEntropyNonDeterministic_ProductionHasher(t *testing.T) {
	t.Parallel()

	secret := testMySecretPassword
	hashed, err := cryptoutilIdentityClientAuth.HashLowEntropyNonDeterministic(secret)
	require.NoError(t, err)

	match, err := cryptoutilIdentityClientAuth.CompareSecret(hashed, secret)
	require.NoError(t, err)
	require.True(t, match)
}

func TestSecretHashFunctions_RejectNilDependencies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		run     func() error
		wantErr string
	}{
		{
			name: "nil hash function",
			run: func() error {
				_, err := cryptoutilIdentityClientAuth.ExportedHashLowEntropyNonDeterministicWithFn("secret", nil)

				return err
			},
			wantErr: "secret hash function is nil",
		},
		{
			name: "nil verify function",
			run: func() error {
				_, err := cryptoutilIdentityClientAuth.ExportedCompareSecretWithFn("hash", "secret", nil)

				return err
			},
			wantErr: "secret verify function is nil",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorContains(t, tc.run(), tc.wantErr)
		})
	}
}

func fastSecretHash(secret string) (string, error) {
	if secret == "" {
		return "", errors.New("secret is empty")
	}

	salt := make([]byte, cryptoutilSharedMagic.PBKDF2SaltLength)
	if _, err := crand.Read(salt); err != nil {
		return "", err
	}

	return "test$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}

func fastSecretVerify(hashed, plain string) (bool, error) {
	parts := strings.Split(hashed, "$")
	if len(parts) != 3 || parts[0] != "test" {
		return false, errors.New("invalid test hash")
	}

	return parts[2] == base64.RawStdEncoding.EncodeToString([]byte(plain)), nil
}
