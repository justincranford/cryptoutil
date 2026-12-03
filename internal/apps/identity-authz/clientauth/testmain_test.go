// Copyright (c) 2025-2026 Justin Cranford.
//

package clientauth

import (
	rsa "crypto/rsa"
	"fmt"
	"os"
	"testing"

	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

var (
	testRSA2048PrivateKey1         *rsa.PrivateKey
	testRSA2048PrivateKey2         *rsa.PrivateKey
	testCertificateFixturesForTest packageTestCertificateFixtures
)

func TestMain(m *testing.M) {
	var (
		err error
		ok  bool
	)

	keyPair, err := cryptoutilSharedCryptoKeygen.GenerateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize2048)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to generate first shared RSA test key: %v\n", err)
		os.Exit(1)
	}

	testRSA2048PrivateKey1, ok = keyPair.Private.(*rsa.PrivateKey)
	if !ok {
		fmt.Fprintln(os.Stderr, "first shared RSA test key has an unexpected private-key type")
		os.Exit(1)
	}

	keyPair, err = cryptoutilSharedCryptoKeygen.GenerateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize2048)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to generate second shared RSA test key: %v\n", err)
		os.Exit(1)
	}

	testRSA2048PrivateKey2, ok = keyPair.Private.(*rsa.PrivateKey)
	if !ok {
		fmt.Fprintln(os.Stderr, "second shared RSA test key has an unexpected private-key type")
		os.Exit(1)
	}

	testCertificateFixturesForTest, err = initializeTestCertificateFixtures()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize shared test certificate fixtures: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}
