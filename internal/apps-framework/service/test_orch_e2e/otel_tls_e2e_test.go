// Copyright (c) 2025-2026 Justin Cranford.
//
//

//go:build e2e

// Package test_orch_e2e_test provides E2E tests for OTel Collector TLS connectivity.
// These tests reuse a complete running PS-ID stack or initialize one only when no containers or
// certificate volumes exist. CRYPTOUTIL_TLS_E2E_TIER=product reuses the SM product stack.
// The test override exposes OTel OTLP ports to the host; tests verify:
//  1. OTel server TLS: server cert is Cat 2 (public-https-server-entity-otel-collector-contrib)
//  2. App→OTel mTLS: Cat 9 app client cert accepted; no-cert connection rejected
package test_orch_e2e_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	http "net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cryptoutilTestOrchE2E "cryptoutil/internal/apps-framework/service/test_orch_e2e"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

var (
	tlsPSIDSpec    cryptoutilTestOrchE2E.TLSPSIDSpec
	composeManager *cryptoutilTestOrchE2E.ComposeManager
)

const (
	tlsE2EPSIDEnvVarName = "CRYPTOUTIL_TLS_E2E_PSID"
	tlsE2ETierEnvVarName = "CRYPTOUTIL_TLS_E2E_TIER"
	tlsE2EServiceTier    = "service"
	tlsE2EProductTier    = "product"
)

func resolveTLSPSID() string {
	psid := strings.TrimSpace(os.Getenv(tlsE2EPSIDEnvVarName))
	if psid == "" {
		return cryptoutilSharedMagic.OTLPServiceSMKMS
	}

	return psid
}

func TestMain(m *testing.M) {
	selectedPSID := resolveTLSPSID()

	spec, err := cryptoutilTestOrchE2E.NewTLSPSIDSpec(selectedPSID)
	if err != nil {
		fmt.Printf("ERROR: test-orch spec init failed for psid=%q (set %s to one of %v): %v\n",
			selectedPSID,
			tlsE2EPSIDEnvVarName,
			cryptoutilTestOrchE2E.SupportedTLSPSIDs(),
			err,
		)

		os.Exit(1)
	}

	spec, err = configureTLSStack(spec, strings.TrimSpace(os.Getenv(tlsE2ETierEnvVarName)))
	if err != nil {
		fmt.Printf("ERROR: invalid TLS E2E stack configuration: %v\n", err)
		os.Exit(1)
	}

	tlsPSIDSpec = spec

	cm := cryptoutilTestOrchE2E.NewComposeManager(spec)
	composeManager = cm

	ctx := context.Background()
	startedByTest := false

	stackRunning, err := cm.IsStackRunning(ctx)
	if err != nil {
		fmt.Printf("ERROR: failed to inspect existing Compose stack: %v\n", err)

		os.Exit(1)
	}

	switch {
	case stackRunning:
		fmt.Printf("Reusing the running E2E stack for psid=%q without running PKI initialization.\n", selectedPSID)
	default:
		hasContainers, err := cm.HasAnyContainers(ctx)
		if err != nil {
			fmt.Printf("ERROR: failed to inspect existing Compose containers: %v\n", err)

			os.Exit(1)
		}

		if hasContainers {
			fmt.Printf("ERROR: an incomplete Compose stack already exists for psid=%q; refusing to run pki-init against its volumes.\n", selectedPSID)

			os.Exit(1)
		}

		existingCertificateVolumes, err := cm.ExistingCertificateVolumes(ctx)
		if err != nil {
			fmt.Printf("ERROR: failed to inspect certificate volumes before initialization: %v\n", err)

			os.Exit(1)
		}

		if len(existingCertificateVolumes) != 0 {
			fmt.Printf("ERROR: existing certificate volumes %v are not known to be disposable; refusing to run pki-init or otel-certs-init.\n", existingCertificateVolumes)

			os.Exit(1)
		}

		if err := cm.Start(ctx); err != nil {
			fmt.Printf("ERROR: compose up failed: %v\n", err)

			os.Exit(1)
		}

		startedByTest = true
	}

	runtimeSpec, runtimeCertDir, err := materializeRuntimeTLSCredentials(ctx, spec)
	if err != nil {
		fmt.Printf("ERROR: failed to materialize runtime TLS credentials: %v\n", err)

		os.Exit(1)
	}

	tlsPSIDSpec = runtimeSpec

	code := m.Run()

	if startedByTest && runningInCIEnvironment() {
		if err := cm.Stop(ctx); err != nil {
			fmt.Printf("WARNING: compose down failed: %v\n", err)

			code = 1
		}
	} else if startedByTest {
		fmt.Printf("Retaining the local E2E stack for safe reuse; no volumes are removed.\n")
	}

	if err := os.RemoveAll(runtimeCertDir); err != nil {
		fmt.Printf("WARNING: failed to remove test-owned TLS credential directory %q: %v\n", runtimeCertDir, err)

		code = 1
	}

	os.Exit(code)
}

func configureTLSStack(spec cryptoutilTestOrchE2E.TLSPSIDSpec, tier string) (cryptoutilTestOrchE2E.TLSPSIDSpec, error) {
	switch tier {
	case "", tlsE2EServiceTier:
	case tlsE2EProductTier:
		if spec.PSID != cryptoutilSharedMagic.OTLPServiceSMKMS {
			return spec, fmt.Errorf("product-tier TLS E2E is only supported for %q, not %q", cryptoutilSharedMagic.OTLPServiceSMKMS, spec.PSID)
		}

		deploymentsDir := filepath.Dir(filepath.Dir(spec.ComposeFile))
		spec.ComposeFile = filepath.Join(deploymentsDir, "sm", cryptoutilSharedMagic.COMPOSE_YML)

		spec.AppVariants = append([]cryptoutilTestOrchE2E.TLSAppVariantSpec(nil), spec.AppVariants...)
		for i := range spec.AppVariants {
			spec.AppVariants[i].PublicPort += int(cryptoutilSharedMagic.ServiceToProductPortOffset)
		}
	default:
		return spec, fmt.Errorf("unsupported %s value %q; expected service or product", tlsE2ETierEnvVarName, tier)
	}

	return spec, nil
}

func TestConfigureTLSStack(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		psid        string
		tier        string
		wantProduct bool
		wantErr     string
	}{
		{name: "default service", psid: cryptoutilSharedMagic.OTLPServiceSMKMS},
		{name: "explicit service", psid: cryptoutilSharedMagic.OTLPServiceSMKMS, tier: tlsE2EServiceTier},
		{name: "SM product", psid: cryptoutilSharedMagic.OTLPServiceSMKMS, tier: tlsE2EProductTier, wantProduct: true},
		{name: "unsupported product", psid: cryptoutilSharedMagic.OTLPServiceIdentityIDP, tier: tlsE2EProductTier, wantErr: "only supported"},
		{name: "unsupported tier", psid: cryptoutilSharedMagic.OTLPServiceSMKMS, tier: "suite", wantErr: "unsupported"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			original, err := cryptoutilTestOrchE2E.NewTLSPSIDSpec(tc.psid)
			require.NoError(t, err)

			configured, err := configureTLSStack(original, tc.tier)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			require.Equal(t, original.ComposeOverrideFile, configured.ComposeOverrideFile)
			require.Len(t, configured.AppVariants, len(original.AppVariants))

			if tc.wantProduct {
				require.Equal(t, filepath.Join(filepath.Dir(filepath.Dir(original.ComposeFile)), "sm", cryptoutilSharedMagic.COMPOSE_YML), configured.ComposeFile)

				for i, variant := range configured.AppVariants {
					require.Equal(t, original.AppVariants[i].PublicPort+int(cryptoutilSharedMagic.ServiceToProductPortOffset), variant.PublicPort)
				}
			} else {
				require.Equal(t, original.ComposeFile, configured.ComposeFile)
				require.Equal(t, original.AppVariants, configured.AppVariants)
			}
		})
	}
}

func runningInCIEnvironment() bool {
	ciValue := strings.TrimSpace(os.Getenv("CI"))

	return strings.EqualFold(ciValue, "true") || ciValue == "1"
}

func materializeRuntimeTLSCredentials(
	parentCtx context.Context,
	spec cryptoutilTestOrchE2E.TLSPSIDSpec,
) (cryptoutilTestOrchE2E.TLSPSIDSpec, string, error) {
	if len(spec.AppVariants) == 0 {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", fmt.Errorf("E2E TLS credentials require at least one app variant")
	}

	projectRoot := filepath.Clean(filepath.Join(filepath.Dir(spec.ComposeFile), "..", ".."))

	outputRoot := filepath.Join(projectRoot, cryptoutilSharedMagic.CICDExcludeDirTestOutput, "test-orch-e2e")
	if err := os.MkdirAll(outputRoot, 0o700); err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", fmt.Errorf("create test output directory: %w", err)
	}

	runtimeCertDir, err := os.MkdirTemp(outputRoot, "runtime-certificates-")
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", fmt.Errorf("create test-owned TLS credential directory: %w", err)
	}

	cleanupOnError := true
	defer func() {
		if cleanupOnError {
			if cleanupErr := os.RemoveAll(runtimeCertDir); cleanupErr != nil {
				fmt.Fprintf(os.Stderr, "ERROR: failed to remove test-owned TLS credentials %q: %v\n", runtimeCertDir, cleanupErr)
			}
		}
	}()

	copyCtx, cancel := context.WithTimeout(parentCtx, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	defer cancel()

	runtimeSpec := spec
	appServiceName := spec.AppVariants[0].Name
	materializedPaths := make(map[string]string)

	copyContainerFile := func(containerPath, filename string) (string, error) {
		if existingPath, ok := materializedPaths[containerPath]; ok {
			return existingPath, nil
		}

		destination := filepath.Join(runtimeCertDir, filename)
		cmd := exec.CommandContext(copyCtx, "docker", "compose",
			"-f", spec.ComposeFile,
			"-f", spec.ComposeOverrideFile,
			"cp",
			fmt.Sprintf("%s:%s", appServiceName, containerPath),
			destination,
		)

		output, copyErr := cmd.CombinedOutput()
		if copyErr != nil {
			return "", fmt.Errorf("copy %s from app service %s: %w: %s", containerPath, appServiceName, copyErr, strings.TrimSpace(string(output)))
		}

		fileInfo, statErr := os.Stat(destination)
		if statErr != nil {
			return "", fmt.Errorf("stat materialized TLS file %q: %w", destination, statErr)
		}

		if fileInfo.Size() == 0 {
			return "", fmt.Errorf("materialized TLS file %q is empty", destination)
		}

		if chmodErr := os.Chmod(destination, cryptoutilSharedMagic.FilePermissionsDefault); chmodErr != nil {
			return "", fmt.Errorf("restrict permissions on materialized TLS file %q: %w", destination, chmodErr)
		}

		materializedPaths[containerPath] = destination

		return destination, nil
	}

	copyFromCertVolume := func(hostPath string) (string, error) {
		certRoot := filepath.Join(projectRoot, "deployments", spec.PSID, "certs", spec.PSID)

		relativePath, relErr := filepath.Rel(certRoot, hostPath)
		if relErr != nil {
			return "", fmt.Errorf("resolve certificate volume path for %q: %w", hostPath, relErr)
		}

		parentRelativePath := ".." + string(filepath.Separator)
		if relativePath == ".." || strings.HasPrefix(relativePath, parentRelativePath) {
			return "", fmt.Errorf("certificate path %q is outside the generated PS-ID volume", hostPath)
		}

		containerPath := path.Join("/certs", spec.PSID, filepath.ToSlash(relativePath))

		return copyContainerFile(containerPath, filepath.Base(hostPath))
	}

	publicCAContainerPath := path.Join(
		"/certs", spec.PSID, "public-https-server-issuing-ca", "truststore", "public-https-server-issuing-ca.crt",
	)

	runtimeSpec.PublicCACertPath, err = copyContainerFile(publicCAContainerPath, "public-https-server-issuing-ca.crt")
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	for i := range runtimeSpec.AppVariants {
		runtimeSpec.AppVariants[i].ClientCertPath, err = copyFromCertVolume(spec.AppVariants[i].ClientCertPath)
		if err != nil {
			return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
		}

		runtimeSpec.AppVariants[i].ClientKeyPath, err = copyFromCertVolume(spec.AppVariants[i].ClientKeyPath)
		if err != nil {
			return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
		}
	}

	runtimeSpec.OTelClientCertPath, err = copyFromCertVolume(spec.OTelClientCertPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	runtimeSpec.OTelClientKeyPath, err = copyFromCertVolume(spec.OTelClientKeyPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	runtimeSpec.OTelHealthClientCertPath, err = copyFromCertVolume(spec.OTelHealthClientCertPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	runtimeSpec.OTelHealthClientKeyPath, err = copyFromCertVolume(spec.OTelHealthClientKeyPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	runtimeSpec.GrafanaInfraCertPath, err = copyFromCertVolume(spec.GrafanaInfraCertPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	runtimeSpec.GrafanaInfraKeyPath, err = copyFromCertVolume(spec.GrafanaInfraKeyPath)
	if err != nil {
		return cryptoutilTestOrchE2E.TLSPSIDSpec{}, "", err
	}

	cleanupOnError = false

	return runtimeSpec, runtimeCertDir, nil
}

func TestOtelHealthTLSRejection(t *testing.T) {
	t.Parallel()

	cryptoutilTestOrchE2E.WaitForOTelHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	cryptoutilTestOrchE2E.AssertOTelHealthTLSRejections(t, tlsPSIDSpec)
}

// TestOtelServerTLS_GRPC verifies OTel gRPC :4317 TLS handshake succeeds with valid Cat 9 client cert.
// The server must present a Cat 2 cert (CN=public-https-server-entity-otel-collector-contrib).
func TestOtelServerTLS_GRPC(t *testing.T) {
	t.Parallel()

	cryptoutilTestOrchE2E.WaitForOTelHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	caPool := cryptoutilTestOrchE2E.LoadCACertPool(t, tlsPSIDSpec.PublicCACertPath)
	clientCert := cryptoutilTestOrchE2E.LoadClientCert(t, tlsPSIDSpec.OTelClientCertPath, tlsPSIDSpec.OTelClientKeyPath)

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      caPool,
		ServerName:   cryptoutilSharedMagic.IME2EOtelCollectorContainer,
		Certificates: []tls.Certificate{clientCert},
	}

	addr := fmt.Sprintf("127.0.0.1:%d", tlsPSIDSpec.OTelGRPCPort)
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: cryptoutilSharedMagic.IMDefaultTimeout}, "tcp", addr, tlsCfg)
	require.NoError(t, err, "TLS dial to OTel gRPC %s must succeed with valid Cat 9 client cert", addr)

	defer func() { _ = conn.Close() }()

	certs := conn.ConnectionState().PeerCertificates
	require.NotEmpty(t, certs, "OTel gRPC server must present a certificate")

	cn := certs[0].Subject.CommonName
	assert.Equal(t, tlsPSIDSpec.OTelServerCertCN, cn,
		"OTel gRPC server cert CN must be Cat 2 identity")
}

// TestOtelServerTLS_HTTP verifies OTel HTTP :4318 TLS handshake succeeds with valid Cat 9 client cert.
// The server must present a Cat 2 cert (CN=public-https-server-entity-otel-collector-contrib).
func TestOtelServerTLS_HTTP(t *testing.T) {
	t.Parallel()

	cryptoutilTestOrchE2E.WaitForOTelHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	caPool := cryptoutilTestOrchE2E.LoadCACertPool(t, tlsPSIDSpec.PublicCACertPath)
	clientCert := cryptoutilTestOrchE2E.LoadClientCert(t, tlsPSIDSpec.OTelClientCertPath, tlsPSIDSpec.OTelClientKeyPath)

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      caPool,
		ServerName:   cryptoutilSharedMagic.IME2EOtelCollectorContainer,
		Certificates: []tls.Certificate{clientCert},
	}

	transport := &http.Transport{
		TLSClientConfig:   tlsCfg,
		DisableKeepAlives: true,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   cryptoutilSharedMagic.IMDefaultTimeout,
	}

	url := fmt.Sprintf("https://127.0.0.1:%d", tlsPSIDSpec.OTelHTTPPort)
	resp, err := client.Get(url) //nolint:noctx // Direct TLS verification, no context needed.
	require.NoError(t, err, "OTel HTTP must accept the configured client certificate")

	defer func() { _ = resp.Body.Close() }()

	t.Logf("OTel HTTP TLS handshake succeeded: status=%d", resp.StatusCode)
}

// TestOtelMTLS_Rejection verifies that connections WITHOUT a client cert are rejected by OTel.
// The OTel Collector is configured with client_ca_file (Cat 8 CA), so no-cert connections must fail.
func TestOtelMTLS_Rejection(t *testing.T) {
	t.Parallel()

	cryptoutilTestOrchE2E.WaitForOTelHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	caPool := cryptoutilTestOrchE2E.LoadCACertPool(t, tlsPSIDSpec.PublicCACertPath)

	// No client cert — OTel must reject this connection.
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		RootCAs:    caPool,
		ServerName: cryptoutilSharedMagic.IME2EOtelCollectorContainer,
		// Deliberately NO Certificates — tests Cat 8 client CA enforcement.
	}

	addr := fmt.Sprintf("127.0.0.1:%d", tlsPSIDSpec.OTelGRPCPort)

	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: cryptoutilSharedMagic.IMDefaultTimeout}, "tcp", addr, tlsCfg)
	if err == nil {
		defer func() { _ = conn.Close() }()

		require.NoError(t, conn.SetReadDeadline(time.Now().UTC().Add(cryptoutilSharedMagic.IMDefaultTimeout)))
		_, err = conn.Read(make([]byte, 1))
	}

	require.Error(t, err, "OTel gRPC must reject a missing client certificate")
	require.Contains(t, strings.ToLower(err.Error()), cryptoutilSharedMagic.TLSName)
}
