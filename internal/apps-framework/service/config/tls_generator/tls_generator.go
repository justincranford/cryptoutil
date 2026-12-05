// Copyright (c) 2025-2026 Justin Cranford.
package tls_generator

import (
	"bytes"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"time"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilSharedCryptoAsn1 "cryptoutil/internal/shared/crypto/asn1"
	cryptoutilSharedCryptoCertificate "cryptoutil/internal/shared/crypto/certificate"
	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	errorFailedToGenerateCAKeyPair         = "failed to generate CA key pair"
	errorFailedToCreateCASubjects          = "failed to create CA subjects"
	errorFailedToGenerateServerKeyPair     = "failed to generate server key pair"
	errorFailedToBuildTLSCertificate       = "failed to build TLS certificate"
	errorFailedToPEMEncodeCertChain        = "failed to PEM-encode certificate chain"
	errorFailedToPEMEncodeCACertificate    = "failed to PEM-encode CA certificate"
	errorFailedToPEMEncodeServerPrivateKey = "failed to PEM-encode server private key"
)

type tlsGenerationOperations struct {
	generateECDSAKeyPair func(elliptic.Curve) (*cryptoutilSharedCryptoKeygen.KeyPair, error)
	createCASubjects     func([]*cryptoutilSharedCryptoKeygen.KeyPair, string, time.Duration) ([]*cryptoutilSharedCryptoCertificate.Subject, error)
	createEndEntity      func(*cryptoutilSharedCryptoCertificate.Subject, *cryptoutilSharedCryptoKeygen.KeyPair, string, time.Duration, []string, []net.IP, []string, []*url.URL, x509.KeyUsage, []x509.ExtKeyUsage) (*cryptoutilSharedCryptoCertificate.Subject, error)
	buildTLSCertificate  func(*cryptoutilSharedCryptoCertificate.Subject) (*tls.Certificate, *x509.CertPool, *x509.CertPool, error)
	pemEncodeCertChain   func([]*x509.Certificate) ([]byte, error)
	pemEncodeCert        func(any) ([]byte, error)
	pemEncodeKey         func(any) ([]byte, error)
}

func defaultTLSGenerationOperations() tlsGenerationOperations {
	return tlsGenerationOperations{
		generateECDSAKeyPair: cryptoutilSharedCryptoKeygen.GenerateECDSAKeyPair,
		createCASubjects:     cryptoutilSharedCryptoCertificate.CreateCASubjects,
		createEndEntity:      cryptoutilSharedCryptoCertificate.CreateEndEntitySubject,
		buildTLSCertificate:  cryptoutilSharedCryptoCertificate.BuildTLSCertificate,
		pemEncodeCertChain:   cryptoutilSharedCryptoAsn1.PEMEncodeCertChain,
		pemEncodeCert:        cryptoutilSharedCryptoAsn1.PEMEncode,
		pemEncodeKey:         cryptoutilSharedCryptoAsn1.PEMEncode,
	}
}

// GenerateTLSMaterial creates TLS configuration based on the specified mode.
//
// Supports three modes:
//   - TLSProvisionModeStatic: Uses pre-provided certificate chain and private key.
//   - TLSProvisionModeMixed: Uses pre-provided CA to sign dynamically generated server certificate.
//   - TLSProvisionModeAuto: Fully auto-generates 3-tier CA hierarchy and server certificate.
//
// Returns TLSMaterial containing tls.Config and certificate pools for client validation.
func GenerateTLSMaterial(cfg *TLSGeneratedSettings) (*cryptoutilAppsFrameworkServiceConfig.TLSMaterial, error) {
	if cfg == nil {
		return nil, fmt.Errorf("TLS config cannot be nil")
	}

	// Prefer explicit static certificates when provided (server cert + chain + key).
	if len(cfg.StaticCertPEM) > 0 && len(cfg.StaticKeyPEM) > 0 {
		return generateTLSMaterialStatic(cfg)
	}

	// If only partial static material is provided, return informative errors.
	if len(cfg.StaticCertPEM) == 0 && len(cfg.StaticKeyPEM) > 0 {
		return nil, fmt.Errorf("static mode requires StaticCertPEM")
	}

	if len(cfg.StaticKeyPEM) == 0 && len(cfg.StaticCertPEM) > 0 {
		return nil, fmt.Errorf("static mode requires StaticKeyPEM")
	}

	// If only CA material present, instruct caller to pre-generate server certificate.
	if len(cfg.MixedCACertPEM) > 0 || len(cfg.MixedCAKeyPEM) > 0 {
		return nil, fmt.Errorf("mixed CA material provided; please generate server certificate using GenerateServerCertFromCA and supply StaticCertPEM/StaticKeyPEM")
	}

	return nil, fmt.Errorf("no TLS certificate material provided; populate StaticCertPEM and StaticKeyPEM or use helper generation functions")
}

// generateTLSMaterialStatic uses pre-provided TLS certificates (production mode).
func generateTLSMaterialStatic(cfg *TLSGeneratedSettings) (*cryptoutilAppsFrameworkServiceConfig.TLSMaterial, error) {
	// Parse TLS certificate and private key.
	cert, err := tls.X509KeyPair(cfg.StaticCertPEM, cfg.StaticKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to parse static TLS certificate: %w", err)
	}

	// Build certificate pools from chain.
	rootCAPool := x509.NewCertPool()
	intermediateCAPool := x509.NewCertPool()

	// Parse all certificates in chain.
	block, rest := pem.Decode(cfg.StaticCertPEM)

	var certCount int

	for block != nil {
		if block.Type == cryptoutilSharedMagic.StringPEMTypeCertificate {
			parsedCert, parseErr := x509.ParseCertificate(block.Bytes)
			if parseErr != nil {
				return nil, fmt.Errorf("failed to parse certificate %d: %w", certCount, parseErr)
			}

			certCount++

			// First cert is leaf (server), skip.
			// Last cert is root CA, add to rootCAPool.
			// Middle certs are intermediates, add to intermediateCAPool.
			if certCount > 1 {
				// Determine if this is a root CA (self-signed: Subject == Issuer).
				if parsedCert.Subject.String() == parsedCert.Issuer.String() {
					rootCAPool.AddCert(parsedCert)
				} else {
					intermediateCAPool.AddCert(parsedCert)
				}
			}
		}

		block, rest = pem.Decode(rest)
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
		ClientCAs:    rootCAPool,
		ClientAuth:   tls.NoClientCert, // Can be upgraded to RequireAndVerifyClientCert if needed.
	}

	return &cryptoutilAppsFrameworkServiceConfig.TLSMaterial{
		Config:             tlsConfig,
		RootCAPool:         rootCAPool,
		IntermediateCAPool: intermediateCAPool,
	}, nil
}

// GenerateServerCertFromCA generates a server certificate signed by the provided CA
// and returns a TLSGeneratedSettings containing StaticCertPEM (server cert + CA chain)
// and StaticKeyPEM (server private key). The CA material is expected to be PEM-encoded.
// The complete CA certificate chain is preserved in the generated server chain.
func GenerateServerCertFromCA(caCertPEM, caKeyPEM []byte, dns []string, ips []string, validityDays int) (*TLSGeneratedSettings, error) {
	return generateServerCertFromCAWithOperations(caCertPEM, caKeyPEM, dns, ips, validityDays, defaultTLSGenerationOperations())
}

func generateServerCertFromCAWithOperations(caCertPEM, caKeyPEM []byte, dns []string, ips []string, validityDays int, operations tlsGenerationOperations) (*TLSGeneratedSettings, error) {
	if len(caCertPEM) == 0 {
		return nil, fmt.Errorf("mixed mode requires CA certificate PEM")
	} else if len(caKeyPEM) == 0 {
		return nil, fmt.Errorf("mixed mode requires CA private key PEM")
	}

	caCertChain, err := parseCACertificateChain(caCertPEM)
	if err != nil {
		return nil, err
	}

	caCert := caCertChain[0]

	// Parse CA private key using shared PEM decoder (handles RSA, EC, PKCS8 automatically).
	caPrivateKey, err := cryptoutilSharedCryptoAsn1.PEMDecode(caKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to decode CA private key PEM: %w", err)
	}

	// Generate server key pair (ECDSA P-384).
	serverKeyPair, err := operations.generateECDSAKeyPair(elliptic.P384())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToGenerateServerKeyPair, err)
	}

	// Parse IP addresses.
	ipAddresses := make([]net.IP, len(ips))
	for i, ipStr := range ips {
		ipAddresses[i] = net.ParseIP(ipStr)
		if ipAddresses[i] == nil {
			return nil, fmt.Errorf("invalid IP address: %s", ipStr)
		}
	}

	// Set default validity if not specified.
	if validityDays <= 0 {
		validityDays = cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year
	}

	duration := time.Duration(validityDays) * cryptoutilSharedMagic.HoursPerDay * time.Hour //nolint:mnd // Duration calculation (24 hours per day).

	// Create CA Subject from parsed certificate chain.
	issuerSubject := &cryptoutilSharedCryptoCertificate.Subject{
		SubjectName: caCert.Subject.CommonName,
		IssuerName:  caCert.Issuer.CommonName,
		IsCA:        true,
		KeyMaterial: cryptoutilSharedCryptoCertificate.KeyMaterial{
			CertificateChain: caCertChain,
			PrivateKey:       caPrivateKey,
		},
	}

	// Generate server certificate signed by CA.
	serverSubject, err := operations.createEndEntity(
		issuerSubject,
		serverKeyPair,
		"Server Certificate",
		duration,
		dns,
		ipAddresses,
		nil,
		nil,
		x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment,
		[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create server certificate: %w", err)
	}

	// Build TLS certificate from server subject to validate and obtain chains.
	_, _, _, err = operations.buildTLSCertificate(serverSubject)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToBuildTLSCertificate, err)
	}

	// Compose PEM chain: server cert first, then issuer certs.
	pemChain, err := operations.pemEncodeCertChain(serverSubject.KeyMaterial.CertificateChain)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToPEMEncodeCertChain, err)
	}

	// PEM-encode server private key.
	privateKeyPEM, err := operations.pemEncodeKey(serverKeyPair.Private)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToPEMEncodeServerPrivateKey, err)
	}

	return &TLSGeneratedSettings{
		StaticCertPEM: pemChain,
		StaticKeyPEM:  privateKeyPEM,
		// Echo back CA material for reference.
		MixedCACertPEM: caCertPEM,
		MixedCAKeyPEM:  caKeyPEM,
	}, nil
}

func parseCACertificateChain(caCertPEM []byte) ([]*x509.Certificate, error) {
	var caCertChain []*x509.Certificate

	for remaining := caCertPEM; len(bytes.TrimSpace(remaining)) > 0; {
		block, rest := pem.Decode(remaining)
		if block == nil || block.Type != cryptoutilSharedMagic.StringPEMTypeCertificate {
			return nil, fmt.Errorf("failed to decode CA certificate PEM")
		}

		caCert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse CA certificate: %w", err)
		}

		caCertChain = append(caCertChain, caCert)
		remaining = rest
	}

	if len(caCertChain) == 0 {
		return nil, fmt.Errorf("failed to decode CA certificate PEM")
	}

	return caCertChain, nil
}

// GenerateAutoTLSGeneratedSettings creates a new CA hierarchy and a server certificate
// for the provided DNS names and IP addresses, returning a TLSGeneratedSettings with
// StaticCertPEM (server cert + chain) and StaticKeyPEM populated.
func GenerateAutoTLSGeneratedSettings(dns []string, ips []string, validityDays int) (*TLSGeneratedSettings, error) {
	return generateAutoTLSGeneratedSettingsWithOperations(dns, ips, validityDays, defaultTLSGenerationOperations())
}

func generateAutoTLSGeneratedSettingsWithOperations(dns []string, ips []string, validityDays int, operations tlsGenerationOperations) (*TLSGeneratedSettings, error) {
	// Default validity if not provided.
	if validityDays <= 0 {
		validityDays = cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year
	}

	// Calculate validity period.
	duration := time.Duration(validityDays) * cryptoutilSharedMagic.HoursPerDay * time.Hour

	// Generate 3-tier CA hierarchy (Root → Intermediate → Server CA keys).
	caKeyPairs := make([]*cryptoutilSharedCryptoKeygen.KeyPair, cryptoutilSharedMagic.DefaultTLSAutoCAChainTiers-1) // Root CA and Intermediate CA (2 CAs).

	var err error

	for i := range caKeyPairs {
		caKeyPairs[i], err = operations.generateECDSAKeyPair(elliptic.P384())
		if err != nil {
			return nil, fmt.Errorf("failed to generate CA key pair %d: %w", i, err)
		}
	}

	// Create CA subjects (Root → Intermediate).
	caSubjects, err := operations.createCASubjects(caKeyPairs, "Auto-Generated CA", duration)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToCreateCASubjects, err)
	}

	// CRITICAL: Save issuing CA private key before CreateCASubjects clears it.
	issuingCAPrivateKey := caKeyPairs[len(caKeyPairs)-1].Private

	// Generate server key pair.
	serverKeyPair, err := operations.generateECDSAKeyPair(elliptic.P384())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToGenerateServerKeyPair, err)
	}

	// Parse IP addresses.
	ipAddresses := make([]net.IP, len(ips))
	for i, ipStr := range ips {
		ipAddresses[i] = net.ParseIP(ipStr)
		if ipAddresses[i] == nil {
			return nil, fmt.Errorf("invalid IP address: %s", ipStr)
		}
	}

	// Use the issuing CA (last in chain) to sign server certificate.
	// Restore the private key that was cleared by CreateCASubjects.
	issuingCA := caSubjects[len(caSubjects)-1]
	issuingCA.KeyMaterial.PrivateKey = issuingCAPrivateKey

	serverSubject, err := operations.createEndEntity(
		issuingCA,
		serverKeyPair,
		"Auto-Generated Server Certificate",
		duration,
		dns,
		ipAddresses,
		nil, // No email addresses.
		nil, // No URIs.
		x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment,
		[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create server certificate: %w", err)
	}

	// Validate by building TLS certificate.
	_, _, _, err = operations.buildTLSCertificate(serverSubject)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToBuildTLSCertificate, err)
	}

	// Compose PEM chain from server certificate chain.
	pemChain, err := operations.pemEncodeCertChain(serverSubject.KeyMaterial.CertificateChain)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToPEMEncodeCertChain, err)
	}

	// PEM-encode server private key.
	privateKeyPEM, err := operations.pemEncodeKey(serverKeyPair.Private)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorFailedToPEMEncodeServerPrivateKey, err)
	}

	return &TLSGeneratedSettings{
		StaticCertPEM: pemChain,
		StaticKeyPEM:  privateKeyPEM,
	}, nil
}

// GenerateTestCA creates a test CA certificate and private key for use in mixed mode tests.
// Returns CA certificate PEM, CA private key PEM, and any error.
func GenerateTestCA() (caCertPEM []byte, caKeyPEM []byte, err error) {
	return generateTestCAWithOperations(defaultTLSGenerationOperations())
}

func generateTestCAWithOperations(operations tlsGenerationOperations) (caCertPEM []byte, caKeyPEM []byte, err error) {
	// Generate CA key pair using ECDSA P-384.
	caKeyPair, err := operations.generateECDSAKeyPair(elliptic.P384())
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", errorFailedToGenerateCAKeyPair, err)
	}

	// Create 1-tier CA (just a root CA for simplicity in tests).
	duration := time.Duration(cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year) * cryptoutilSharedMagic.HoursPerDay * time.Hour

	caSubjects, err := operations.createCASubjects([]*cryptoutilSharedCryptoKeygen.KeyPair{caKeyPair}, "Test CA", duration)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", errorFailedToCreateCASubjects, err)
	}

	// Get the CA certificate.
	ca := caSubjects[0]
	caCert := ca.KeyMaterial.CertificateChain[0]

	// Encode CA certificate to PEM.
	caCertPEM, err = operations.pemEncodeCert(caCert)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", errorFailedToPEMEncodeCACertificate, err)
	}

	// Encode CA private key to PEM.
	caKeyPEM, err = operations.pemEncodeKey(caKeyPair.Private)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to PEM-encode CA private key: %w", err)
	}

	return caCertPEM, caKeyPEM, nil
}
