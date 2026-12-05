// Copyright (c) 2025-2026 Justin Cranford.
package digests

import (
	sha256 "crypto/sha256"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestVerifyClientSecret_LegacyAndVersioned(t *testing.T) {
	t.Parallel()

	const (
		testSecret          = "client-secret"
		testWrongSecret     = "wrong-client-secret"
		legacyVersionPrefix = "{legacy}"
	)

	legacyHash, err := PBKDF2WithParams(testSecret, &PBKDF2Params{
		Version:    "legacy",
		HashName:   cryptoutilSharedMagic.PBKDF2DefaultHashName,
		Iterations: 1,
		SaltLength: 16,
		KeyLength:  32,
		HashFunc:   sha256.New,
	})
	require.NoError(t, err)

	legacyHash = strings.TrimPrefix(legacyHash, legacyVersionPrefix)

	versionedHash, err := PBKDF2WithParams(testSecret, &PBKDF2Params{
		Version:    "1",
		HashName:   cryptoutilSharedMagic.PBKDF2DefaultHashName,
		Iterations: 1,
		SaltLength: 16,
		KeyLength:  32,
		HashFunc:   sha256.New,
	})
	require.NoError(t, err)

	tests := []struct {
		name     string
		stored   string
		provided string
		want     bool
		wantErr  string
	}{
		{name: "legacy hash matches", stored: legacyHash, provided: testSecret, want: true},
		{name: "legacy hash mismatch", stored: legacyHash, provided: testWrongSecret},
		{name: "versioned hash matches", stored: versionedHash, provided: testSecret, want: true},
		{name: "versioned hash mismatch", stored: versionedHash, provided: testWrongSecret},
		{
			name:     "malformed legacy hash",
			stored:   "$pbkdf2-sha256$invalid",
			provided: testSecret,
			wantErr:  "invalid versioned hash format",
		},
		{
			name:     "unrecognized legacy algorithm",
			stored:   "$pbkdf2-sha384$invalid",
			provided: testSecret,
			wantErr:  "unsupported hash format",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := VerifyClientSecret(tc.stored, tc.provided)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.False(t, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
