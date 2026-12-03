// Copyright (c) 2025-2026 Justin Cranford.
package clientauth

import (
	"crypto"
	crand "crypto/rand"
	rsa "crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const testExpiredClientCertificateCommonName = "Expired Client"

type testCertificatePairOptions struct {
	includeCRLDistributionPoints bool
	includeOCSP                  bool
}

type testCertificatePair struct {
	caCert       *x509.Certificate
	clientCert   *x509.Certificate
	caPrivateKey *rsa.PrivateKey
}

type testCertificateValidatorFixtures struct {
	trustedCA         *x509.Certificate
	validClientCert   *x509.Certificate
	expiredClientCert *x509.Certificate
	untrustedCert     *x509.Certificate
}

type packageTestCertificateFixtures struct {
	revocationPairs map[testCertificatePairOptions]testCertificatePair
	validator       testCertificateValidatorFixtures
}

func initializeTestCertificateFixtures() (packageTestCertificateFixtures, error) {
	now := time.Now().UTC()
	validity := cryptoutilSharedMagic.HoursPerDay * time.Hour

	trustedCA, err := createTestCACertificate(testRSA2048PrivateKey1, now)
	if err != nil {
		return packageTestCertificateFixtures{}, err
	}

	untrustedCA, err := createTestCACertificate(testRSA2048PrivateKey2, now)
	if err != nil {
		return packageTestCertificateFixtures{}, err
	}

	fixtures := packageTestCertificateFixtures{
		revocationPairs: make(map[testCertificatePairOptions]testCertificatePair),
		validator: testCertificateValidatorFixtures{
			trustedCA: trustedCA,
		},
	}

	pairOptions := []testCertificatePairOptions{
		{},
		{includeCRLDistributionPoints: true},
		{includeOCSP: true},
		{includeCRLDistributionPoints: true, includeOCSP: true},
	}

	for _, options := range pairOptions {
		clientTemplate := newTestClientCertificateTemplate(
			now,
			cryptoutilSharedMagic.AnswerToLifeUniverseEverything,
			cryptoutilSharedMagic.TestClientName,
			[]string{testTestOrg},
		)

		clientTemplate.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		if options.includeCRLDistributionPoints {
			clientTemplate.CRLDistributionPoints = []string{"http://127.0.0.1:9999/test.crl"}
		}

		if options.includeOCSP {
			clientTemplate.OCSPServer = []string{testHTTP1270019998Ocsp}
		}

		clientCert, err := createTestCertificate(clientTemplate, trustedCA, &testRSA2048PrivateKey2.PublicKey, testRSA2048PrivateKey1)
		if err != nil {
			return packageTestCertificateFixtures{}, err
		}

		fixtures.revocationPairs[options] = testCertificatePair{
			caCert:       trustedCA,
			clientCert:   clientCert,
			caPrivateKey: testRSA2048PrivateKey1,
		}
	}

	validClientTemplate := newTestClientCertificateTemplate(now, 2, cryptoutilSharedMagic.TestClientName, nil)
	validClientTemplate.ExtKeyUsage = nil

	fixtures.validator.validClientCert, err = createTestCertificate(
		validClientTemplate,
		trustedCA,
		&testRSA2048PrivateKey2.PublicKey,
		testRSA2048PrivateKey1,
	)
	if err != nil {
		return packageTestCertificateFixtures{}, err
	}

	expiredClientTemplate := newTestClientCertificateTemplate(now, 3, testExpiredClientCertificateCommonName, []string{testTestOrg})
	expiredClientTemplate.NotBefore = now.Add(-cryptoutilSharedMagic.HMACSHA384KeySize * time.Hour)
	expiredClientTemplate.NotAfter = now.Add(-validity)
	expiredClientTemplate.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}

	fixtures.validator.expiredClientCert, err = createTestCertificate(
		expiredClientTemplate,
		trustedCA,
		&testRSA2048PrivateKey2.PublicKey,
		testRSA2048PrivateKey1,
	)
	if err != nil {
		return packageTestCertificateFixtures{}, err
	}

	untrustedClientTemplate := newTestClientCertificateTemplate(now, 4, cryptoutilSharedMagic.TestClientName, nil)
	untrustedClientTemplate.ExtKeyUsage = nil

	fixtures.validator.untrustedCert, err = createTestCertificate(
		untrustedClientTemplate,
		untrustedCA,
		&testRSA2048PrivateKey1.PublicKey,
		testRSA2048PrivateKey2,
	)
	if err != nil {
		return packageTestCertificateFixtures{}, err
	}

	return fixtures, nil
}

func createTestCACertificate(privateKey *rsa.PrivateKey, now time.Time) (*x509.Certificate, error) {
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName:   "Test CA",
			Organization: []string{testTestOrg},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(cryptoutilSharedMagic.HoursPerDay * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	return createTestCertificate(caTemplate, caTemplate, &privateKey.PublicKey, privateKey)
}

func newTestClientCertificateTemplate(now time.Time, serial int64, commonName string, organization []string) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: organization,
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(cryptoutilSharedMagic.HoursPerDay * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
}

func createTestCertificate(
	template, parent *x509.Certificate,
	publicKey any,
	privateKey crypto.Signer,
) (*x509.Certificate, error) {
	certDER, err := x509.CreateCertificate(crand.Reader, template, parent, publicKey, privateKey)
	if err != nil {
		return nil, err
	}

	return x509.ParseCertificate(certDER)
}

func copyTestCertificate(cert *x509.Certificate) *x509.Certificate {
	if cert == nil {
		return nil
	}

	certCopy := *cert

	return &certCopy
}
