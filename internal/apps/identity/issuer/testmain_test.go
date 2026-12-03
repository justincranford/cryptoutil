// Copyright (c) 2025-2026 Justin Cranford.
//

package issuer

import (
	crand "crypto/rand"
	rsa "crypto/rsa"
	"fmt"
	"os"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

var testRSA2048PrivateKey *rsa.PrivateKey

func TestMain(m *testing.M) {
	var err error

	testRSA2048PrivateKey, err = rsa.GenerateKey(crand.Reader, cryptoutilSharedMagic.RSAKeySize2048)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to generate shared RSA test key: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}
