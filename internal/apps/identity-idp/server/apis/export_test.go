// Copyright (c) 2025-2026 Justin Cranford.
package apis

import (
	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityIssuer "cryptoutil/internal/apps/identity/issuer"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
)

func ExportedNewServiceWithFastClientSecretHash(
	config *cryptoutilIdentityConfig.Config,
	repoFactory *cryptoutilIdentityRepository.RepositoryFactory,
	tokenSvc *cryptoutilIdentityIssuer.TokenService,
) *Service {
	service := NewService(config, repoFactory, tokenSvc)
	service.generateClientSecretFn = func() (string, string, error) {
		return generateClientSecret(fastClientSecretHash)
	}

	return service
}
