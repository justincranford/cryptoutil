// Copyright (c) 2025-2026 Justin Cranford.
package rotation

import (
	"encoding/base64"
	"errors"
	"strings"

	"gorm.io/gorm"
)

func newTestSecretRotationService(db *gorm.DB) *SecretRotationService {
	service := NewSecretRotationService(db)
	service.hashSecretFn = fastHashSecret
	service.verifySecretFn = fastVerifySecret

	return service
}

func fastHashSecret(secret string) (string, error) {
	return "test$" + base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}

func fastVerifySecret(hash, secret string) (bool, error) {
	if !strings.HasPrefix(hash, "test$") {
		return false, errors.New("invalid test hash")
	}

	return hash == "test$"+base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}
