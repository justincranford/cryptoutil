// Copyright (c) 2025-2026 Justin Cranford.
package userauth_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityIdpUserauth "cryptoutil/internal/apps/identity-idp/userauth"
)

func newTestUsernamePasswordAuthenticator(
	t *testing.T,
	credentialStore cryptoutilIdentityIdpUserauth.PasswordCredentialStore,
	challengeStore cryptoutilIdentityIdpUserauth.ChallengeStore,
	userStore cryptoutilIdentityIdpUserauth.UserStore,
) *cryptoutilIdentityIdpUserauth.UsernamePasswordAuthenticator {
	t.Helper()

	authenticator, err := cryptoutilIdentityIdpUserauth.NewUsernamePasswordAuthenticatorWithPasswordHashing(
		credentialStore,
		challengeStore,
		userStore,
		nil,
		false,
		fastHashPassword,
		fastVerifyPassword,
	)
	require.NoError(t, err)

	return authenticator
}

func fastHashPassword(password string) (string, error) {
	return "test$" + base64.RawStdEncoding.EncodeToString([]byte(password)), nil
}

func fastVerifyPassword(password, storedHash string) (bool, bool, error) {
	if len(storedHash) < len("test$") || storedHash[:len("test$")] != "test$" {
		return false, false, errors.New("invalid test hash")
	}

	return storedHash == "test$"+base64.RawStdEncoding.EncodeToString([]byte(password)), false, nil
}
