// Copyright (c) 2025 ZREV Enterprises LLC. All rights reserved.
// Use of this source code is governed by the MIT License.

// Package password provides password hashing and compatibility verification.
package password

import (
	"fmt"
	"strings"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
	cryptoutilSharedCryptoPbkdf2 "cryptoutil/internal/shared/crypto/pbkdf2"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

// HashPassword generates the legacy unversioned PBKDF2-HMAC-SHA3-256 format.
func HashPassword(password string) (string, error) {
	return hashPasswordInternal(password, cryptoutilSharedCryptoPbkdf2.HashPassword)
}

func hashPasswordInternal(password string, passwordHashFn func(string) (string, error)) (string, error) {
	hash, err := passwordHashFn(password)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	return hash, nil
}

// VerifyPassword verifies versioned hashes and both historical unversioned digest variants.
//
// Returns: (match bool, needsUpgrade bool, error)
//   - match: true if password matches hash
//   - needsUpgrade: always false (no legacy hash types remain)
//   - error: non-nil if verification fails
func VerifyPassword(password, storedHash string) (bool, bool, error) {
	if password == "" {
		return false, false, fmt.Errorf("password cannot be empty")
	}

	if storedHash == "" {
		return false, false, fmt.Errorf("stored hash cannot be empty")
	}

	if strings.HasPrefix(storedHash, "{") {
		match, err := cryptoutilSharedCryptoDigests.VerifySecret(storedHash, password)
		if err != nil {
			return false, false, fmt.Errorf("pbkdf2 verification failed: %w", err)
		}

		return match, false, nil
	}

	hashType := cryptoutilSharedCryptoPbkdf2.DetectHashType(storedHash)

	switch hashType {
	case cryptoutilSharedMagic.PBKDF2:
		return verifyLegacyPasswordWithFallback(
			password,
			storedHash,
			cryptoutilSharedCryptoPbkdf2.VerifyPassword,
			cryptoutilSharedCryptoDigests.VerifySecret,
		)

	default:
		return false, false, fmt.Errorf("unknown hash type: %s", hashType)
	}
}

func verifyLegacyPasswordWithFallback(
	password, storedHash string,
	legacySHA3VerifyFn func(string, string) (bool, error),
	legacySHA256VerifyFn func(string, string) (bool, error),
) (bool, bool, error) {
	match, needsUpgrade, err := verifyPasswordInternal(password, storedHash, legacySHA3VerifyFn)
	if err != nil || match {
		return match, needsUpgrade, err
	}

	// Older email-password profiles used SHA-256 with the same unversioned label.
	match, err = legacySHA256VerifyFn("{legacy}"+storedHash, password)
	if err != nil {
		return false, false, fmt.Errorf("legacy pbkdf2 verification failed: %w", err)
	}

	return match, false, nil
}

// DetectHashType returns the hash algorithm type from the hash string.
// Supports: "pbkdf2", UNKNOWN.
func DetectHashType(hash string) string {
	return cryptoutilSharedCryptoPbkdf2.DetectHashType(hash)
}

func verifyPasswordInternal(password, storedHash string, passwordVerifyFn func(string, string) (bool, error)) (bool, bool, error) {
	match, err := passwordVerifyFn(password, storedHash)
	if err != nil {
		return false, false, fmt.Errorf("pbkdf2 verification failed: %w", err)
	}

	return match, false, nil // No upgrade needed.
}
