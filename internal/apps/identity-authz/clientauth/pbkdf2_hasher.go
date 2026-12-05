// Copyright (c) 2025-2026 Justin Cranford.
//
//

package clientauth

import (
	crand "crypto/rand"
	sha256 "crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
	cryptoutilSharedCryptoPbkdf2 "cryptoutil/internal/shared/crypto/pbkdf2"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

// PBKDF2Hasher implements SecretHasher using FIPS 140-3 approved PBKDF2-HMAC-SHA256.
type PBKDF2Hasher struct {
	iterations int
	saltLength int
	keyLength  int
}

// NewPBKDF2Hasher creates a new PBKDF2 hasher with FIPS-approved parameters.
func NewPBKDF2Hasher() *PBKDF2Hasher {
	return &PBKDF2Hasher{
		iterations: cryptoutilSharedMagic.PBKDF2Iterations,
		saltLength: cryptoutilSharedMagic.PBKDF2SaltLength,
		keyLength:  cryptoutilSharedMagic.PBKDF2KeyLength,
	}
}

// HashLowEntropyNonDeterministic hashes a plaintext client secret using PBKDF2-HMAC-SHA256.
// Format: $pbkdf2-sha256$iterations$base64(salt)$base64(hash).
func (h *PBKDF2Hasher) HashLowEntropyNonDeterministic(plaintext string) (string, error) {
	// Generate cryptographically secure random salt.
	salt := make([]byte, h.saltLength)
	if _, err := crand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	// Derive key using PBKDF2-HMAC-SHA256.
	hash := pbkdf2.Key([]byte(plaintext), salt, h.iterations, h.keyLength, sha256.New)

	// Encode as: $pbkdf2-sha256$iterations$salt$hash.
	encoded := fmt.Sprintf("$%s$%d$%s$%s",
		cryptoutilSharedMagic.PBKDF2DefaultHashName,
		h.iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)

	return encoded, nil
}

// CompareSecret compares a hashed secret with a plaintext secret using constant-time comparison.
func (h *PBKDF2Hasher) CompareSecret(hashed, plaintext string) error {
	if strings.HasPrefix(hashed, "{") {
		match, err := cryptoutilSharedCryptoDigests.VerifySecret(hashed, plaintext)
		if err != nil {
			return fmt.Errorf("invalid versioned hash: %w", err)
		}

		if !match {
			return fmt.Errorf("client secret mismatch")
		}

		return nil
	}

	// Parse stored hash format: $pbkdf2-sha256$iterations$salt$hash.
	parts := strings.Split(hashed, "$")
	if len(parts) != cryptoutilSharedCryptoPbkdf2.PHCFormatParts || parts[0] != "" || parts[1] != cryptoutilSharedMagic.PBKDF2DefaultHashName {
		return fmt.Errorf("invalid hash format")
	}

	iterations, err := strconv.Atoi(parts[2])
	if err != nil {
		return fmt.Errorf("invalid iterations: %w", err)
	}

	if iterations <= 0 {
		return fmt.Errorf("invalid iterations: must be positive")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return fmt.Errorf("invalid salt encoding: %w", err)
	}

	storedHash, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return fmt.Errorf("invalid hash encoding: %w", err)
	}

	if len(salt) == 0 || len(storedHash) == 0 {
		return fmt.Errorf("salt and derived key must not be empty")
	}

	// Derive key from plaintext using stored salt and iterations.
	derivedHash := pbkdf2.Key([]byte(plaintext), salt, iterations, len(storedHash), sha256.New)

	// Constant-time comparison to prevent timing attacks.
	if subtle.ConstantTimeCompare(derivedHash, storedHash) != 1 {
		return fmt.Errorf("client secret mismatch")
	}

	return nil
}
