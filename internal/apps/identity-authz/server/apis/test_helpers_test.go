// Copyright (c) 2025-2026 Justin Cranford.
//
//

package apis_test

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityAuthz "cryptoutil/internal/apps/identity-authz/server/apis"
	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityMfa "cryptoutil/internal/apps/identity/mfa"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
)

const testPasswordHashPrefix = "test$"

func boolPtr(b bool) *bool {
	return &b
}

func newTestServiceWithFastPasswordHashing(
	t *testing.T,
	config *cryptoutilIdentityConfig.Config,
	repoFactory *cryptoutilIdentityRepository.RepositoryFactory,
	tokenSvc cryptoutilIdentityAuthz.TokenService,
) *cryptoutilIdentityAuthz.Service {
	t.Helper()

	service, err := cryptoutilIdentityAuthz.ExportedNewServiceWithPasswordHashing(
		config,
		repoFactory,
		tokenSvc,
		fastPasswordHashingFunctions(),
	)
	require.NoError(t, err)

	return service
}

func fastPasswordHashingFunctions() cryptoutilIdentityMfa.PasswordHashingFunctions {
	return cryptoutilIdentityAuthz.ExportedFastPasswordHashingFunctions()
}

func fastClientSecretHash(secret string) (string, error) {
	return testPasswordHashPrefix + base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}
