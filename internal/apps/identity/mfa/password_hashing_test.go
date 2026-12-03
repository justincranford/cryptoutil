// Copyright (c) 2025-2026 Justin Cranford.
package mfa_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityEmail "cryptoutil/internal/apps/identity/email"
	cryptoutilIdentityMfa "cryptoutil/internal/apps/identity/mfa"
)

func testPasswordHashingFunctions() cryptoutilIdentityMfa.PasswordHashingFunctions {
	return cryptoutilIdentityMfa.PasswordHashingFunctions{
		Hash: func(password string) (string, error) {
			return "test$" + base64.RawStdEncoding.EncodeToString([]byte(password)), nil
		},
		Verify: func(password, storedHash string) (bool, bool, error) {
			if len(storedHash) < len("test$") || storedHash[:len("test$")] != "test$" {
				return false, false, errors.New("invalid test hash")
			}

			encoded := base64.RawStdEncoding.EncodeToString([]byte(password))

			return storedHash == "test$"+encoded, false, nil
		},
	}
}

func newTestEmailOTPService(
	t *testing.T,
	repo cryptoutilIdentityMfa.EmailOTPRepository,
	emailService cryptoutilIdentityEmail.EmailService,
) *cryptoutilIdentityMfa.EmailOTPService {
	t.Helper()

	service, err := cryptoutilIdentityMfa.NewEmailOTPServiceWithPasswordHashing(repo, emailService, testPasswordHashingFunctions())
	require.NoError(t, err)

	return service
}

func newTestRecoveryCodeService(t *testing.T, repo cryptoutilIdentityMfa.RecoveryCodeRepository) *cryptoutilIdentityMfa.RecoveryCodeService {
	t.Helper()

	service, err := cryptoutilIdentityMfa.NewRecoveryCodeServiceWithPasswordHashing(repo, testPasswordHashingFunctions())
	require.NoError(t, err)

	return service
}

func TestPasswordHashingFunctions_RejectNilFunctions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		hashing cryptoutilIdentityMfa.PasswordHashingFunctions
		wantErr string
	}{
		{name: "missing hash", hashing: cryptoutilIdentityMfa.PasswordHashingFunctions{Verify: testPasswordHashingFunctions().Verify}, wantErr: "hash function is nil"},
		{name: "missing verify", hashing: cryptoutilIdentityMfa.PasswordHashingFunctions{Hash: testPasswordHashingFunctions().Hash}, wantErr: "verify function is nil"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service, err := cryptoutilIdentityMfa.NewRecoveryCodeServiceWithPasswordHashing(nil, tc.hashing)
			require.Nil(t, service)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
