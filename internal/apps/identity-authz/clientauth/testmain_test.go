// Copyright (c) 2025-2026 Justin Cranford.
//

package clientauth

import (
	rsa "crypto/rsa"
	"fmt"
	"log"
	"os"
	"testing"

	cryptoutilTestHelpDB "cryptoutil/internal/apps-framework/service/test_help_db"
	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	testRSA2048PrivateKey1         *rsa.PrivateKey
	testRSA2048PrivateKey2         *rsa.PrivateKey
	testCertificateFixturesForTest packageTestCertificateFixtures
	testDB                         *gorm.DB
)

func TestMain(m *testing.M) {
	db, dbCleanup, err := cryptoutilTestHelpDB.NewInMemorySQLiteDBForTestMain()
	if err != nil {
		panic(err)
	}

	db.Logger = logger.Default.LogMode(logger.Silent)
	if err := db.AutoMigrate(&cryptoutilIdentityDomain.JTIReplayCache{}); err != nil {
		if cleanupErr := dbCleanup(); cleanupErr != nil {
			log.Printf("failed to close test database after migration failure: %v", cleanupErr)
		}

		panic(err)
	}

	testDB = db

	var ok bool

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

	exitCode := m.Run()

	if cleanupErr := dbCleanup(); cleanupErr != nil {
		log.Printf("failed to close test database: %v", cleanupErr)

		exitCode = 1
	}

	os.Exit(exitCode)
}
