// Copyright (c) 2025-2026 Justin Cranford.
package server_test

import (
	"bytes"
	"context"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	http "net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	cryptoutilAppsFrameworkServiceConfigTlsGenerator "cryptoutil/internal/apps-framework/service/config/tls_generator"
	cryptoutilAppsFrameworkServiceServer "cryptoutil/internal/apps-framework/service/server"
	cryptoutilSharedCryptoCertificate "cryptoutil/internal/shared/crypto/certificate"
	cryptoutilSharedCryptoKeygen "cryptoutil/internal/shared/crypto/keygen"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const testPublicServerDNSName = cryptoutilSharedMagic.DefaultOTLPHostnameDefault

func TestPublicServerCheckResponsiveUsesVerifiedLoopback(t *testing.T) {
	t.Parallel()

	tlsSettings, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateAutoTLSGeneratedSettings(
		[]string{testPublicServerDNSName},
		[]string{cryptoutilSharedMagic.IPv4Loopback},
		cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year,
	)
	require.NoError(t, err)
	tlsMaterial, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(tlsSettings)
	require.NoError(t, err)

	server, err := cryptoutilAppsFrameworkServiceServer.NewPublicServerBase(&cryptoutilAppsFrameworkServiceServer.PublicServerConfig{
		BindAddress: cryptoutilSharedMagic.IPv4Loopback,
		Port:        0,
		TLSMaterial: tlsMaterial,
	})
	require.NoError(t, err)

	select {
	case <-server.Started():
		require.FailNow(t, "startup notification must remain open before bind")
	default:
	}

	ctx, cancel := context.WithTimeout(t.Context(), cryptoutilSharedMagic.TestTimeout)
	defer cancel()

	startResult := make(chan error, 1)
	go func() {
		startResult <- server.Start(ctx)
	}()

	select {
	case <-server.Started():
		require.Positive(t, server.ActualPort(), "notification must follow successful bind")
	case startErr := <-startResult:
		require.NoError(t, startErr, "server must bind before returning")
		require.FailNow(t, "server returned without a startup notification")
	case <-ctx.Done():
		require.NoError(t, ctx.Err(), "server startup must finish within the test deadline")
	}

	require.NoError(t, server.CheckResponsive(ctx))

	cancel()

	select {
	case err := <-startResult:
		require.Error(t, err)
	case <-time.After(cryptoutilSharedMagic.TestDefaultServerShutdownTimeout):
		require.FailNow(t, "public server did not stop after cancellation")
	}
}

func TestPublicServerCheckResponsiveUsesMixedCAChain(t *testing.T) {
	t.Parallel()

	caCertPEM, caKeyPEM := createHealthProbeIssuingCAChain(t)
	tlsSettings, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateServerCertFromCA(
		caCertPEM,
		caKeyPEM,
		[]string{testPublicServerDNSName},
		[]string{cryptoutilSharedMagic.IPv4Loopback},
		cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year,
	)
	require.NoError(t, err)

	tlsMaterial, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(tlsSettings)
	require.NoError(t, err)
	require.Len(t, tlsMaterial.Config.Certificates[0].Certificate, 3)

	server, err := cryptoutilAppsFrameworkServiceServer.NewPublicServerBase(&cryptoutilAppsFrameworkServiceServer.PublicServerConfig{
		BindAddress: cryptoutilSharedMagic.IPv4Loopback,
		Port:        0,
		TLSMaterial: tlsMaterial,
	})
	require.NoError(t, err)

	serverCtx, cancelServer := context.WithCancel(t.Context())
	defer cancelServer()

	startResult := make(chan error, 1)
	go func() {
		startResult <- server.Start(serverCtx)
	}()

	select {
	case <-server.Started():
	case startErr := <-startResult:
		require.NoError(t, startErr, "server must bind before returning")
		require.FailNow(t, "server returned without a startup notification")
	case <-time.After(cryptoutilSharedMagic.TestTimeout):
		require.FailNow(t, "server did not bind before the startup deadline")
	}

	issuerBlock, _ := pem.Decode(caCertPEM)
	require.NotNil(t, issuerBlock)
	issuerCert, err := x509.ParseCertificate(issuerBlock.Bytes)
	require.NoError(t, err)

	issuerCAPool := x509.NewCertPool()
	issuerCAPool.AddCert(issuerCert)

	probeCtx, cancelProbe := context.WithTimeout(t.Context(), cryptoutilSharedMagic.TestTimeout)
	defer cancelProbe()

	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: issuerCAPool},
		DisableKeepAlives: true,
	}}
	request, err := http.NewRequestWithContext(
		probeCtx,
		http.MethodGet,
		server.PublicBaseURL()+cryptoutilSharedMagic.IdentityE2EHealthEndpoint,
		nil,
	)
	require.NoError(t, err)

	response, err := client.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.NoError(t, response.Body.Close())

	err = server.CheckResponsive(probeCtx)
	require.NoError(t, err)

	cancelServer()

	select {
	case err := <-startResult:
		require.Error(t, err)
	case <-time.After(cryptoutilSharedMagic.TestDefaultServerShutdownTimeout):
		require.FailNow(t, "public server did not stop after cancellation")
	}
}

func TestPublicServerCheckResponsiveRejectsUnboundListener(t *testing.T) {
	t.Parallel()

	settings, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateAutoTLSGeneratedSettings(
		[]string{testPublicServerDNSName},
		[]string{cryptoutilSharedMagic.IPv4Loopback},
		cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year,
	)
	require.NoError(t, err)
	material, err := cryptoutilAppsFrameworkServiceConfigTlsGenerator.GenerateTLSMaterial(settings)
	require.NoError(t, err)

	server, err := cryptoutilAppsFrameworkServiceServer.NewPublicServerBase(&cryptoutilAppsFrameworkServiceServer.PublicServerConfig{
		BindAddress: cryptoutilSharedMagic.IPv4Loopback,
		TLSMaterial: material,
	})
	require.NoError(t, err)

	require.ErrorContains(t, server.CheckResponsive(t.Context()), "not bound")
}

func createHealthProbeIssuingCAChain(t *testing.T) ([]byte, []byte) {
	t.Helper()

	duration := time.Duration(cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year) *
		cryptoutilSharedMagic.HoursPerDay * time.Hour

	issuingKeyPair, err := cryptoutilSharedCryptoKeygen.GenerateECDSAKeyPair(elliptic.P384())
	require.NoError(t, err)
	rootKeyPair, err := cryptoutilSharedCryptoKeygen.GenerateECDSAKeyPair(elliptic.P384())
	require.NoError(t, err)

	caSubjects, err := cryptoutilSharedCryptoCertificate.CreateCASubjects(
		[]*cryptoutilSharedCryptoKeygen.KeyPair{issuingKeyPair, rootKeyPair},
		"Health Probe CA",
		duration,
	)
	require.NoError(t, err)

	issuingCA := caSubjects[0]

	var caCertPEM bytes.Buffer
	for _, certificate := range issuingCA.KeyMaterial.CertificateChain {
		require.NoError(t, pem.Encode(&caCertPEM, &pem.Block{
			Type:  cryptoutilSharedMagic.StringPEMTypeCertificate,
			Bytes: certificate.Raw,
		}))
	}

	caKeyDER, err := x509.MarshalPKCS8PrivateKey(issuingCA.KeyMaterial.PrivateKey)
	require.NoError(t, err)

	caKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  cryptoutilSharedMagic.StringPEMTypePKCS8PrivateKey,
		Bytes: caKeyDER,
	})

	return caCertPEM.Bytes(), caKeyPEM
}
