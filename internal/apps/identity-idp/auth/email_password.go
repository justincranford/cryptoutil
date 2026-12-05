// Copyright (c) 2025-2026 Justin Cranford.
//
//

// Package auth provides authentication mechanisms including email-password, MFA, and other auth flows.
package auth

import (
	"context"
	"fmt"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilIdentityAppErr "cryptoutil/internal/apps/identity/apperr"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"
	cryptoutilSharedCryptoPassword "cryptoutil/internal/shared/crypto/password"
)

// EmailPasswordProfile implements email/password authentication.
type EmailPasswordProfile struct {
	userRepo cryptoutilIdentityRepository.UserRepository
}

// NewEmailPasswordProfile creates a new email/password authentication profile.
func NewEmailPasswordProfile(userRepo cryptoutilIdentityRepository.UserRepository) *EmailPasswordProfile {
	return &EmailPasswordProfile{
		userRepo: userRepo,
	}
}

// Name returns the profile name.
func (p *EmailPasswordProfile) Name() string {
	return "email_password"
}

// Authenticate performs email/password authentication.
func (p *EmailPasswordProfile) Authenticate(ctx context.Context, credentials map[string]string) (*cryptoutilIdentityDomain.User, error) {
	email, ok := credentials[cryptoutilSharedMagic.ClaimEmail]
	if !ok || email == "" {
		return nil, fmt.Errorf("%w: missing email", cryptoutilIdentityAppErr.ErrInvalidCredentials)
	}

	password, ok := credentials["password"]
	if !ok || password == "" {
		return nil, fmt.Errorf("%w: missing password", cryptoutilIdentityAppErr.ErrInvalidCredentials)
	}

	// Fetch user by email.
	user, err := p.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("%w: user lookup failed: %w", cryptoutilIdentityAppErr.ErrInvalidCredentials, err)
	}

	// Validate versioned and historical password hashes.
	match, _, err := cryptoutilSharedCryptoPassword.VerifyPassword(password, user.PasswordHash)
	if err != nil || !match {
		return nil, fmt.Errorf("%w: invalid credentials", cryptoutilIdentityAppErr.ErrInvalidCredentials)
	}

	return user, nil
}

// RequiresMFA indicates whether this profile requires multi-factor authentication.
func (p *EmailPasswordProfile) RequiresMFA() bool {
	return true // Email/password typically requires 2FA.
}

// ValidateCredentials validates the credential format.
func (p *EmailPasswordProfile) ValidateCredentials(credentials map[string]string) error {
	email, ok := credentials[cryptoutilSharedMagic.ClaimEmail]
	if !ok || email == "" {
		return fmt.Errorf("%w: missing email", cryptoutilIdentityAppErr.ErrInvalidCredentials)
	}

	password, ok := credentials["password"]
	if !ok || password == "" {
		return fmt.Errorf("%w: missing password", cryptoutilIdentityAppErr.ErrInvalidCredentials)
	}

	return nil
}
