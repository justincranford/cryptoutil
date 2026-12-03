// Copyright (c) 2025-2026 Justin Cranford.
package clientauth

import (
	rsa "crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
)

type ExportedCertificateValidatorTestFixtures struct {
	TrustedCA         *x509.Certificate
	ValidClientCert   *x509.Certificate
	ExpiredClientCert *x509.Certificate
	UntrustedCert     *x509.Certificate
}

func ExportedTestRSA2048PrivateKey1() *rsa.PrivateKey {
	return testRSA2048PrivateKey1
}

func ExportedTestCertificateValidatorFixtures() ExportedCertificateValidatorTestFixtures {
	fixtures := testCertificateFixturesForTest.validator

	return ExportedCertificateValidatorTestFixtures{
		TrustedCA:         copyTestCertificate(fixtures.trustedCA),
		ValidClientCert:   copyTestCertificate(fixtures.validClientCert),
		ExpiredClientCert: copyTestCertificate(fixtures.expiredClientCert),
		UntrustedCert:     copyTestCertificate(fixtures.untrustedCert),
	}
}

func ExportedNewFastPBKDF2Hasher() *PBKDF2Hasher {
	return newFastPBKDF2Hasher()
}

func newFastPBKDF2Hasher() *PBKDF2Hasher {
	hasher := NewPBKDF2Hasher()
	hasher.iterations = 1

	return hasher
}

func ExportedHashLowEntropyNonDeterministicWithFn(
	secret string,
	hashFn func(string) (string, error),
) (string, error) {
	return hashLowEntropyNonDeterministicWithFn(secret, hashFn)
}

func ExportedCompareSecretWithFn(
	hashed, plain string,
	verifyFn func(string, string) (bool, error),
) (bool, error) {
	return compareSecretWithFn(hashed, plain, verifyFn)
}

func fastSecretHashForTest(secret string) (string, error) {
	if secret == "" {
		return "", errors.New("secret is empty")
	}

	return "test$" + base64.RawStdEncoding.EncodeToString([]byte(secret)), nil
}

func fastSecretVerifyForTest(hashed, plain string) (bool, error) {
	if !strings.HasPrefix(hashed, "test$") {
		return false, errors.New("invalid test hash")
	}

	return hashed == "test$"+base64.RawStdEncoding.EncodeToString([]byte(plain)), nil
}
