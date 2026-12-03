// Copyright (c) 2025-2026 Justin Cranford.
package apis

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilIdentityClientAuth "cryptoutil/internal/apps/identity-authz/clientauth"
	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityEmail "cryptoutil/internal/apps/identity/email"
	cryptoutilIdentityMfa "cryptoutil/internal/apps/identity/mfa"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
	cryptoutilIdentityRotation "cryptoutil/internal/apps/identity/rotation"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	testPasswordHashPrefix = "test$"
	testPasswordHashParts  = 3
)

func ExportedRunCleanupForTest(ctx context.Context, cleanupService *CleanupService) {
	cleanupService.runCleanup(ctx)
}

func ExportedNewServiceWithPasswordHashing(
	config *cryptoutilIdentityConfig.Config,
	repoFactory *cryptoutilIdentityRepository.RepositoryFactory,
	tokenSvc TokenService,
	hashing cryptoutilIdentityMfa.PasswordHashingFunctions,
) (*Service, error) {
	service := NewService(config, repoFactory, tokenSvc)

	emailOTPService, err := cryptoutilIdentityMfa.NewEmailOTPServiceWithPasswordHashing(
		repoFactory.EmailOTPRepository(),
		cryptoutilIdentityEmail.NewMockEmailService(),
		hashing,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to configure test email OTP service: %w", err)
	}

	totpService, err := cryptoutilIdentityMfa.NewTOTPServiceWithPasswordHashing(repoFactory.DB(), hashing)
	if err != nil {
		return nil, fmt.Errorf("failed to configure test TOTP service: %w", err)
	}

	recoveryCodeService, err := cryptoutilIdentityMfa.NewRecoveryCodeServiceWithPasswordHashing(
		repoFactory.RecoveryCodeRepository(),
		hashing,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to configure test recovery-code service: %w", err)
	}

	service.emailOTPService = emailOTPService
	service.totpService = totpService
	service.recoveryCodeService = recoveryCodeService
	service.hashClientSecretFn = fastClientSecretHash

	rotationService, err := cryptoutilIdentityRotation.NewSecretRotationServiceWithHashing(
		repoFactory.DB(),
		fastClientSecretHash,
		fastClientSecretVerify,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to configure test client-secret rotation service: %w", err)
	}

	service.clientAuth = cryptoutilIdentityClientAuth.NewRegistry(repoFactory, config, rotationService)

	return service, nil
}

func fastPasswordHash(password string) (string, error) {
	salt := make([]byte, cryptoutilSharedMagic.PBKDF2SaltLength)
	if _, err := crand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate test password hash salt: %w", err)
	}

	return testPasswordHashPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString([]byte(password)), nil
}

func fastPasswordVerify(password, storedHash string) (bool, bool, error) {
	parts := strings.Split(storedHash, "$")
	if len(parts) != testPasswordHashParts || parts[0] != "test" {
		return false, false, errors.New("invalid test hash")
	}

	if _, err := base64.RawStdEncoding.DecodeString(parts[1]); err != nil {
		return false, false, fmt.Errorf("invalid test hash salt: %w", err)
	}

	return parts[2] == base64.RawStdEncoding.EncodeToString([]byte(password)), false, nil
}

func ExportedFastPasswordHashingFunctions() cryptoutilIdentityMfa.PasswordHashingFunctions {
	return cryptoutilIdentityMfa.PasswordHashingFunctions{
		Hash:   fastPasswordHash,
		Verify: fastPasswordVerify,
	}
}

func newTestServiceWithFastPasswordHashing(
	t *testing.T,
	config *cryptoutilIdentityConfig.Config,
	repoFactory *cryptoutilIdentityRepository.RepositoryFactory,
	tokenSvc TokenService,
) *Service {
	t.Helper()

	service, err := ExportedNewServiceWithPasswordHashing(config, repoFactory, tokenSvc, cryptoutilIdentityMfa.PasswordHashingFunctions{
		Hash:   fastPasswordHash,
		Verify: fastPasswordVerify,
	})
	require.NoError(t, err)

	return service
}

func fastClientSecretHash(secret string) (string, error) {
	return testPasswordHashPrefix + base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}

func fastClientSecretVerify(storedHash, secret string) (bool, error) {
	if len(storedHash) < len(testPasswordHashPrefix) || storedHash[:len(testPasswordHashPrefix)] != testPasswordHashPrefix {
		return false, errors.New("invalid test hash")
	}

	return storedHash == testPasswordHashPrefix+base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}
