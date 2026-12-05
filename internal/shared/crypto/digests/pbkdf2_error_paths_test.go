// Copyright (c) 2025-2026 Justin Cranford.
package digests

import (
	sha256 "crypto/sha256"
	"errors"
	"hash"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

// errTestInjectFailure is used to inject errors into injectable vars.
var errTestInjectFailure = errors.New("test: injected failure")

// TestPBKDF2WithParams_ErrorPaths tests error handling for PBKDF2WithParams.
func TestPBKDF2WithParams_ErrorPaths(t *testing.T) {
	t.Parallel()

	validParams := &PBKDF2Params{
		Version:    "1",
		HashName:   cryptoutilSharedMagic.PBKDF2Prefix,
		Iterations: cryptoutilSharedMagic.PBKDF2Iterations,
		SaltLength: cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes,
		KeyLength:  cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes,
		HashFunc:   func() hash.Hash { return sha256.New() }, // Required for PBKDF2
	}

	tests := []struct {
		name          string
		secret        string
		params        *PBKDF2Params
		expectedError bool
		errorContains string
	}{
		{
			name:          "empty_secret",
			secret:        "",
			params:        validParams,
			expectedError: true,
			errorContains: valueSecretEmpty,
		},
		{
			name:          "nil_params",
			secret:        testTestSecret,
			params:        nil,
			expectedError: true,
			errorContains: valueParameterSetNil,
		},
		{
			name:          "valid_short_secret",
			secret:        "abc",
			params:        validParams,
			expectedError: false,
		},
		{
			name:          "valid_long_secret",
			secret:        strings.Repeat("long", cryptoutilSharedMagic.JoseJAMaxMaterials), // 400 chars
			params:        validParams,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hash, err := PBKDF2WithParams(tt.secret, tt.params)

			if tt.expectedError {
				require.Error(t, err, "Expected error for %s", tt.name)

				if tt.errorContains != "" {
					require.Contains(t, err.Error(), tt.errorContains, "Error message should contain expected substring")
				}

				require.Empty(t, hash, "Hash should be empty when error occurs")
			} else {
				require.NoError(t, err, "Expected no error for %s", tt.name)
				require.NotEmpty(t, hash, "Hash should not be empty")
				require.Contains(t, hash, "{1}$pbkdf2-sha256$", "Hash should have correct format")
			}
		})
	}
}

// TestVerifySecret_ErrorPaths tests error handling for VerifySecret.
func TestVerifySecret_ErrorPaths(t *testing.T) {
	t.Parallel()

	const emptySaltOrKey = "salt and derived key must not be empty"

	tests := []struct {
		name          string
		stored        string
		provided      string
		expectedValid bool
		expectedError bool
		errorContains string
	}{
		{
			name:          "empty_stored_hash",
			stored:        "",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: valueStoredHashEmpty,
		},
		{
			name:          "non_versioned_format",
			stored:        "pbkdf2-sha256$600000$salt$dk",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: testUnsupportedHashFormat,
		},
		{
			name:          "invalid_parts_count",
			stored:        "{1}$pbkdf2-sha256$600000",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: "invalid versioned hash format (expected",
		},
		{
			name:          "malformed_version",
			stored:        "1$pbkdf2-sha256$600000$c2FsdA$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: testUnsupportedHashFormat,
		},
		{
			name:          "invalid_iterations",
			stored:        "{1}$pbkdf2-sha256$abc$c2FsdA$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: testInvalidIterations,
		},
		{
			name:          "negative_iterations",
			stored:        "{1}$pbkdf2-sha256$-1000$c2FsdA$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: testInvalidIterations,
		},
		{
			name:          "iterations_with_suffix",
			stored:        "{1}$pbkdf2-sha256$1suffix$c2FsdA$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedError: true,
			errorContains: testInvalidIterations,
		},
		{
			name:          "malformed_base64_salt",
			stored:        "{1}$pbkdf2-sha256$600000$!!!invalid!!!$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: "invalid salt encoding",
		},
		{
			name:          "malformed_base64_dk",
			stored:        "{1}$pbkdf2-sha256$600000$c2FsdA$!!!invalid!!!",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: "invalid dk encoding",
		},
		{
			name:          "empty_salt",
			stored:        "{1}$pbkdf2-sha256$1$$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedError: true,
			errorContains: emptySaltOrKey,
		},
		{
			name:          "empty_derived_key",
			stored:        "{1}$pbkdf2-sha256$1$c2FsdA$",
			provided:      testTestSecret,
			expectedError: true,
			errorContains: emptySaltOrKey,
		},
		{
			name:          "unsupported_hash_algorithm",
			stored:        "{1}$pbkdf2-md5$600000$c2FsdA$ZGVyaXZlZA",
			provided:      testTestSecret,
			expectedValid: false,
			expectedError: true,
			errorContains: "unsupported hash algorithm",
		},
		{
			name:          "sha384_valid_format",
			stored:        "{1}$pbkdf2-sha384$600000$VGVzdFNhbHQxMjM0NTY3ODkwMTIzNDU2Nzg5MDEy$dGVzdF9kZXJpdmVkX2tleV80OF9ieXRlc19sb25nX2Zvcl9zaGEzODQ",
			provided:      testTestSecret,
			expectedValid: false, // Will fail hash comparison (fake hash)
			expectedError: false,
		},
		{
			name:          "sha512_valid_format",
			stored:        "{1}$pbkdf2-sha512$600000$VGVzdFNhbHQxMjM0NTY3ODkwMTIzNDU2Nzg5MDEy$dGVzdF9kZXJpdmVkX2tleV82NF9ieXRlc19sb25nX2Zvcl9zaGE1MTJfaGFzaF90ZXN0",
			provided:      testTestSecret,
			expectedValid: false, // Will fail hash comparison (fake hash)
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			valid, err := VerifySecret(tt.stored, tt.provided)

			if tt.expectedError {
				require.Error(t, err, "Expected error for %s", tt.name)

				if tt.errorContains != "" {
					require.Contains(t, err.Error(), tt.errorContains, "Error message should contain expected substring")
				}

				require.False(t, valid, "Valid should be false when error occurs")
			} else {
				require.NoError(t, err, "Expected no error for %s", tt.name)
				require.Equal(t, tt.expectedValid, valid, "Valid flag should match expected")
			}
		})
	}
}

func TestVerifySecretWithParams_InvalidInputs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		provided      string
		params        *PBKDF2Params
		errorContains string
	}{
		{
			name:          "empty secret input",
			provided:      "",
			params:        &PBKDF2Params{},
			errorContains: valueSecretEmpty,
		},
		{
			name:          "nil parameters",
			provided:      testTestSecret,
			params:        nil,
			errorContains: valueParameterSetNil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			valid, err := VerifySecretWithParams("{1}$pbkdf2-sha256$1$c2FsdA$ZGVyaXZlZA", tc.provided, tc.params)

			require.ErrorContains(t, err, tc.errorContains)
			require.False(t, valid)
		})
	}
}

// TestParsePbkdf2Params_ErrorPaths tests error handling for parsePbkdf2Params (indirectly via VerifySecret).
// This test is redundant with TestVerifySecret_ErrorPaths but provides explicit coverage.
func TestParsePbkdf2Params_CoverageCheck(t *testing.T) {
	t.Parallel()

	// These cases exercise parsePbkdf2Params branches not directly tested elsewhere
	tests := []struct {
		name          string
		stored        string
		errorContains string
	}{
		{
			name:          "version_without_closing_brace",
			stored:        "{1$pbkdf2-sha256$600000$c2FsdA$ZGVyaXZlZA",
			errorContains: "invalid version format",
		},
		{
			name:          "version_without_opening_brace",
			stored:        "1}$pbkdf2-sha256$600000$c2FsdA$ZGVyaXZlZA",
			errorContains: testUnsupportedHashFormat,
		},
		{
			name:          "zero_iterations",
			stored:        "{1}$pbkdf2-sha256$0$c2FsdA$ZGVyaXZlZA",
			errorContains: testInvalidIterations,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			valid, err := VerifySecret(tt.stored, "any_secret")
			require.Error(t, err, "Expected error for %s", tt.name)
			require.Contains(t, err.Error(), tt.errorContains, "Error message should contain expected substring")
			require.False(t, valid, "Valid should be false when error occurs")
		})
	}
}

// TestPBKDF2WithParams_RandReadError tests pbkdf2WithParamsInternal when crypto/rand.Read fails.
func TestPBKDF2WithParams_RandReadError(t *testing.T) {
	t.Parallel()

	params := &PBKDF2Params{
		Version:    "1",
		HashName:   cryptoutilSharedMagic.PBKDF2Prefix,
		Iterations: cryptoutilSharedMagic.PBKDF2Iterations,
		SaltLength: cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes,
		KeyLength:  cryptoutilSharedMagic.RealmMinBearerTokenLengthBytes,
		HashFunc:   func() hash.Hash { return sha256.New() },
	}

	stubRandReadFn := func(_ []byte) (int, error) { return 0, errTestInjectFailure }

	_, err := pbkdf2WithParamsInternal("testsecret", params, stubRandReadFn)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to generate salt")
}

// TestHKDF_ReadError tests hkdfInternal when the internal Read call fails.
func TestHKDF_ReadError(t *testing.T) {
	t.Parallel()

	stubReadFn := func(_ interface{ Read([]byte) (int, error) }, _ []byte) (int, error) {
		return 0, errTestInjectFailure
	}

	_, err := hkdfInternal(cryptoutilSharedMagic.SHA256, []byte("secret"), []byte("salt"), []byte("info"), sha256.Size, stubReadFn)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to compute HKDF")
}
