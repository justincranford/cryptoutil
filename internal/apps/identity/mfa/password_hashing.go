// Copyright (c) 2025-2026 Justin Cranford.
package mfa

import (
	"errors"

	cryptoutilSharedCryptoPassword "cryptoutil/internal/shared/crypto/password"
)

// PasswordHashingFunctions supplies password hashing operations to MFA services.
type PasswordHashingFunctions struct {
	Hash   func(string) (string, error)
	Verify func(string, string) (bool, bool, error)
}

func defaultPasswordHashingFunctions() PasswordHashingFunctions {
	return PasswordHashingFunctions{
		Hash:   cryptoutilSharedCryptoPassword.HashPassword,
		Verify: cryptoutilSharedCryptoPassword.VerifyPassword,
	}
}

func (f PasswordHashingFunctions) validate() error {
	switch {
	case f.Hash == nil:
		return errors.New("password hash function is nil")
	case f.Verify == nil:
		return errors.New("password verify function is nil")
	default:
		return nil
	}
}
