// Copyright (c) 2025-2026 Justin Cranford.
package clientauth

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilSharedCryptoDigests "cryptoutil/internal/shared/crypto/digests"
)

const (
	testBasicAuthenticator = "basic"
	testPostAuthenticator  = "post"
)

func TestNewBasicAndPostAuthenticators_ProductionVerifierWiring(t *testing.T) {
	t.Parallel()

	authenticators := []struct {
		name         string
		verifySecret func(string, string) (bool, error)
	}{
		{name: testBasicAuthenticator, verifySecret: NewBasicAuthenticator(nil).verifySecretFn},
		{name: testPostAuthenticator, verifySecret: NewPostAuthenticator(nil).verifySecretFn},
	}

	for _, authenticator := range authenticators {
		t.Run(authenticator.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(
				t,
				reflect.ValueOf(cryptoutilSharedCryptoDigests.VerifyClientSecret).Pointer(),
				reflect.ValueOf(authenticator.verifySecret).Pointer(),
			)
		})
	}
}
