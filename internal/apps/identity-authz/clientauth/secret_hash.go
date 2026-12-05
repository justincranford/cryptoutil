// Copyright (c) 2025-2026 Justin Cranford.
//
//

package clientauth

import (
	"fmt"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
	cryptoutilSharedCryptoHash "cryptoutil/internal/shared/crypto/hash"
)

// HashLowEntropyNonDeterministic hashes a client secret using PBKDF2-HMAC-SHA256 (FIPS 140-3 approved).
// Returns a versioned PBKDF2 hash string.
func HashLowEntropyNonDeterministic(secret string) (string, error) {
	return hashLowEntropyNonDeterministicWithFn(secret, cryptoutilSharedCryptoHash.HashLowEntropyNonDeterministic)
}

func hashLowEntropyNonDeterministicWithFn(
	secret string,
	hashFn func(string) (string, error),
) (string, error) {
	if hashFn == nil {
		return "", fmt.Errorf("secret hash function is nil")
	}

	hash, err := hashFn(secret)
	if err != nil {
		return "", fmt.Errorf("failed to hash secret: %w", err)
	}

	return hash, nil
}

// CompareSecret compares a hashed secret with a plain secret using constant-time comparison.
// The hash may use either versioned or legacy client-secret PBKDF2 format.
func CompareSecret(hashed, plain string) (bool, error) {
	return compareSecretWithFn(hashed, plain, cryptoutilSharedCryptoDigests.VerifyClientSecret)
}

func compareSecretWithFn(
	hashed, plain string,
	verifyFn func(string, string) (bool, error),
) (bool, error) {
	if verifyFn == nil {
		return false, fmt.Errorf("secret verify function is nil")
	}

	match, err := verifyFn(hashed, plain)
	if err != nil {
		return false, fmt.Errorf("failed to verify secret: %w", err)
	}

	return match, nil
}
