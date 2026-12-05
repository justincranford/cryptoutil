// Copyright (c) 2025 ZREV Enterprises LLC. All rights reserved.
// Use of this source code is governed by the MIT License.

package password

import (
	sha256 "crypto/sha256"
	"errors"
	"strings"
	"testing"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestVerifyPassword_VersionedAndLegacySHA256(t *testing.T) {
	t.Parallel()

	const (
		correctPassword     = "legacy-sha256-password"
		wrongPassword       = "incorrect-password"
		legacyVersionPrefix = "{legacy}"
	)

	params := &cryptoutilSharedCryptoDigests.PBKDF2Params{
		Version:    "legacy",
		HashName:   cryptoutilSharedMagic.PBKDF2DefaultHashName,
		Iterations: 1,
		SaltLength: 16,
		KeyLength:  32,
		HashFunc:   sha256.New,
	}
	legacyHash, err := cryptoutilSharedCryptoDigests.PBKDF2WithParams(correctPassword, params)
	require.NoError(t, err)

	legacyHash = strings.TrimPrefix(legacyHash, legacyVersionPrefix)

	params.Version = "1"
	versionedHash, err := cryptoutilSharedCryptoDigests.PBKDF2WithParams(correctPassword, params)
	require.NoError(t, err)

	tests := []struct {
		name        string
		password    string
		storedHash  string
		wantMatch   bool
		wantUpgrade bool
	}{
		{name: "versioned hash matches", password: correctPassword, storedHash: versionedHash, wantMatch: true},
		{name: "versioned hash mismatch", password: wrongPassword, storedHash: versionedHash},
		{name: "legacy SHA-256 hash matches", password: correctPassword, storedHash: legacyHash, wantMatch: true},
		{name: "legacy SHA-256 hash mismatch", password: wrongPassword, storedHash: legacyHash},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			match, needsUpgrade, err := VerifyPassword(tc.password, tc.storedHash)

			require.NoError(t, err)
			require.Equal(t, tc.wantMatch, match)
			require.Equal(t, tc.wantUpgrade, needsUpgrade)
		})
	}
}

func TestVerifyLegacyPasswordWithFallback_VerifierErrors(t *testing.T) {
	t.Parallel()

	primaryErr := errors.New("injected primary verifier error")
	fallbackErr := errors.New("injected fallback verifier error")
	tests := []struct {
		name                string
		primaryVerifyFn     func(string, string) (bool, error)
		fallbackVerifyFn    func(string, string) (bool, error)
		wantMatch           bool
		wantErr             string
		wantFallbackInvoked bool
	}{
		{
			name: "primary verifier error",
			primaryVerifyFn: func(string, string) (bool, error) {
				return false, primaryErr
			},
			fallbackVerifyFn: func(string, string) (bool, error) {
				return false, nil
			},
			wantErr: "pbkdf2 verification failed",
		},
		{
			name: "primary verifier match",
			primaryVerifyFn: func(string, string) (bool, error) {
				return true, nil
			},
			fallbackVerifyFn: func(string, string) (bool, error) {
				return false, nil
			},
			wantMatch: true,
		},
		{
			name: "fallback verifier error",
			primaryVerifyFn: func(string, string) (bool, error) {
				return false, nil
			},
			fallbackVerifyFn: func(string, string) (bool, error) {
				return false, fallbackErr
			},
			wantErr:             "legacy pbkdf2 verification failed",
			wantFallbackInvoked: true,
		},
		{
			name: "fallback verifier mismatch",
			primaryVerifyFn: func(string, string) (bool, error) {
				return false, nil
			},
			fallbackVerifyFn: func(string, string) (bool, error) {
				return false, nil
			},
			wantFallbackInvoked: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fallbackInvoked := false
			fallbackVerifyFn := func(stored, provided string) (bool, error) {
				fallbackInvoked = true

				return tc.fallbackVerifyFn(stored, provided)
			}
			match, needsUpgrade, err := verifyLegacyPasswordWithFallback("password", "stored-hash", tc.primaryVerifyFn, fallbackVerifyFn)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.False(t, match)
				require.False(t, needsUpgrade)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.wantMatch, match)
				require.False(t, needsUpgrade)
			}

			require.Equal(t, tc.wantFallbackInvoked, fallbackInvoked)
		})
	}
}
