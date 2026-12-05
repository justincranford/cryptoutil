// Copyright (c) 2025 ZREV Enterprises LLC. All rights reserved.
// Use of this source code is governed by the MIT License.

// Package pbkdf2 provides the legacy unversioned PBKDF2-HMAC-SHA3-256 password format.
package pbkdf2

import (
	crand "crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/sha3"
)

const (
	// Iterations600k is the OWASP 2025 recommended minimum for PBKDF2-HMAC-SHA256.
	Iterations600k = 600000

	// MinOWASP2023Iterations is the OWASP 2023 minimum iteration count (for backward compatibility).
	MinOWASP2023Iterations = 210000

	// SaltLength32 is 256 bits of salt.
	SaltLength32 = 32

	// KeyLength32 is 256 bits of derived key.
	KeyLength32 = 32

	// PHCFormatParts is the expected number of parts in PHC format hash.
	PHCFormatParts = 5
)

// HashPassword generates a legacy PBKDF2-HMAC-SHA3-256 hash of the password.
// Its historical PHC label is $pbkdf2-sha256$600000$<base64-salt>$<base64-hash>.
func HashPassword(password string) (string, error) {
	return HashPasswordWithIterations(password, Iterations600k)
}

// HashPasswordWithIterations allows customizing iteration count for testing.
func HashPasswordWithIterations(password string, iterations int) (string, error) {
	return hashPasswordWithIterationsInternal(password, iterations, crand.Read)
}

// hashPasswordWithIterationsInternal is the testable core of HashPasswordWithIterations with injectable randReadFn.
func hashPasswordWithIterationsInternal(password string, iterations int, randReadFn func([]byte) (int, error)) (string, error) {
	if password == "" {
		return "", fmt.Errorf("password cannot be empty")
	}

	if iterations < MinOWASP2023Iterations {
		return "", fmt.Errorf("iterations must be at least %d (OWASP 2023 minimum), got %d", MinOWASP2023Iterations, iterations)
	}

	// Generate cryptographically secure random salt.
	salt := make([]byte, SaltLength32)
	if _, err := randReadFn(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	// Preserve the historical SHA3-256 digest despite the format's SHA-256 label.
	hash := pbkdf2.Key([]byte(password), salt, iterations, KeyLength32, sha3.New256)

	// Encode in PHC format.
	saltB64 := base64.RawStdEncoding.EncodeToString(salt)
	hashB64 := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf("$pbkdf2-sha256$%d$%s$%s", iterations, saltB64, hashB64), nil
}

// VerifyPassword verifies a password against a PBKDF2 hash.
// Returns true if password matches, false otherwise.
func VerifyPassword(password, storedHash string) (bool, error) {
	if password == "" {
		return false, fmt.Errorf("password cannot be empty")
	}

	if storedHash == "" {
		return false, fmt.Errorf("stored hash cannot be empty")
	}

	// Parse PHC format: $pbkdf2-sha256$iterations$salt$hash
	parts := strings.Split(storedHash, "$")
	if len(parts) != PHCFormatParts {
		return false, fmt.Errorf("invalid hash format: expected %d parts, got %d", PHCFormatParts, len(parts))
	}

	if parts[0] != "" {
		return false, fmt.Errorf("invalid hash format: expected empty first part")
	}

	if parts[1] != cryptoutilSharedMagic.PBKDF2Prefix {
		return false, fmt.Errorf("invalid hash algorithm: expected pbkdf2-sha256, got %s", parts[1])
	}

	iterations, err := strconv.Atoi(parts[2])
	if err != nil {
		return false, fmt.Errorf("invalid iterations: %w", err)
	}

	if iterations <= 0 {
		return false, fmt.Errorf("invalid iterations: must be positive")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false, fmt.Errorf("invalid salt encoding: %w", err)
	}

	storedHashBytes, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("invalid hash encoding: %w", err)
	}

	if len(salt) == 0 || len(storedHashBytes) == 0 {
		return false, fmt.Errorf("salt and derived key must not be empty")
	}

	// Derive key with same parameters.
	computedHash := pbkdf2.Key([]byte(password), salt, iterations, len(storedHashBytes), sha3.New256)

	// Constant-time comparison to prevent timing attacks.
	if subtle.ConstantTimeCompare(computedHash, storedHashBytes) == 1 {
		return true, nil
	}

	return false, nil
}

// DetectHashType returns the hash algorithm type from the hash string.
// Supports: "pbkdf2", UNKNOWN.
func DetectHashType(hash string) string {
	if strings.HasPrefix(hash, "$pbkdf2-sha256$") {
		return cryptoutilSharedMagic.PBKDF2
	}

	return cryptoutilSharedMagic.UNKNOWN
}
