// Copyright (c) 2025-2026 Justin Cranford.
//
//

package apis

import (
	"encoding/base64"
	"errors"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	testify "github.com/stretchr/testify/require"
)

const testClientSecretHashPrefix = "test$"

func TestGenerateClientSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{"generate and verify secret"},
		{"generate unique secrets"},
		{"secret length validation"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plaintext, hashed, err := generateClientSecret(fastClientSecretHash)

			testify.NoError(t, err)
			testify.NotEmpty(t, plaintext)
			testify.NotEmpty(t, hashed)

			// Verify the plaintext is base64 encoded.
			decoded, err := base64.StdEncoding.DecodeString(plaintext)
			testify.NoError(t, err)
			testify.Len(t, decoded, clientSecretLength)

			// Verify the hashed secret can validate the plaintext.
			valid, err := fastClientSecretVerify(hashed, plaintext)
			testify.NoError(t, err)
			testify.True(t, valid)

			// Verify wrong plaintext fails validation.
			wrongValid, err := fastClientSecretVerify(hashed, "wrong_secret")
			testify.NoError(t, err)
			testify.False(t, wrongValid)
		})
	}
}

func TestGenerateClientSecretUniqueness(t *testing.T) {
	t.Parallel()

	// Generate multiple secrets and verify they're all unique.
	secrets := make(map[string]bool)

	for i := 0; i < cryptoutilSharedMagic.JoseJADefaultMaxMaterials; i++ {
		plaintext, hashed, err := generateClientSecret(fastClientSecretHash)
		testify.NoError(t, err)

		// Verify plaintext is unique.
		testify.False(t, secrets[plaintext], "duplicate plaintext generated")
		secrets[plaintext] = true

		// Verify hashed is unique.
		testify.False(t, secrets[hashed], "duplicate hashed secret generated")
		secrets[hashed] = true
	}
}

func fastClientSecretHash(secret string) (string, error) {
	return fastClientSecretHashValue(secret), nil
}

func fastClientSecretVerify(storedHash, secret string) (bool, error) {
	if len(storedHash) < len(testClientSecretHashPrefix) || storedHash[:len(testClientSecretHashPrefix)] != testClientSecretHashPrefix {
		return false, errors.New("invalid test hash")
	}

	return storedHash == fastClientSecretHashValue(secret), nil
}

func fastClientSecretHashValue(secret string) string {
	return testClientSecretHashPrefix + base64.RawStdEncoding.EncodeToString([]byte(secret))
}

func TestGenerateClientSecret_RejectNilHashFunction(t *testing.T) {
	t.Parallel()

	plaintext, hashed, err := generateClientSecret(nil)

	testify.Empty(t, plaintext)
	testify.Empty(t, hashed)
	testify.ErrorContains(t, err, "hash function is nil")
}
