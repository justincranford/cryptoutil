// Copyright (c) 2025-2026 Justin Cranford.
package health_endpoint_presence

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func newTestLogger() *cryptoutilCmdCicdCommon.Logger {
	return cryptoutilCmdCicdCommon.NewLogger("test")
}

const testServiceName = "im"

func mkServiceWithServer(t *testing.T, root, product, service string) {
	t.Helper()

	serverDir := filepath.Join(root, "internal", "apps", product, service, cryptoutilSharedMagic.CMD_SERVER)
	require.NoError(t, os.MkdirAll(serverDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(serverDir, "server.go"),
		[]byte("package server\n"), cryptoutilSharedMagic.CacheFilePermissions))
}

func TestCheckInDir_ServiceWithHealthEndpoints_Passes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	mkServiceWithServer(t, tmp, cryptoutilSharedMagic.SMProductName, testServiceName)
	// Write a file containing both required health patterns.
	serverFile := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SMProductName, testServiceName, cryptoutilSharedMagic.CMD_SERVER, "server.go")
	require.NoError(t, os.WriteFile(serverFile, []byte(`package server
// registers livez and readyz endpoints
func (s *Server) Start() { }
`), cryptoutilSharedMagic.CacheFilePermissions))

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.NoError(t, err)
}

func TestCheckInDir_ServiceMissingHealthEndpoints_Fails(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	mkServiceWithServer(t, tmp, cryptoutilSharedMagic.SMProductName, testServiceName)
	// server.go has no health endpoint references.
	serverFile := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SMProductName, testServiceName, cryptoutilSharedMagic.CMD_SERVER, "server.go")
	require.NoError(t, os.WriteFile(serverFile, []byte(`package server
func (s *Server) Start() { }
`), cryptoutilSharedMagic.CacheFilePermissions))

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.Error(t, err)
	require.Contains(t, err.Error(), "health endpoint presence violations")
}

func TestCheckInDir_SkipCicdProduct_Passes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	cicdDir := filepath.Join(tmp, "internal", "apps", "cicd", "linter", cryptoutilSharedMagic.CMD_SERVER)
	require.NoError(t, os.MkdirAll(cicdDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(cicdDir, "server.go"), []byte("package server\n"), cryptoutilSharedMagic.CacheFilePermissions))

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.NoError(t, err)
}

func TestCheckInDir_SkipSkeletonProduct_Passes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	skeletonDir := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SkeletonProductName, cryptoutilSharedMagic.SkeletonTemplateServiceName, cryptoutilSharedMagic.CMD_SERVER)
	require.NoError(t, os.MkdirAll(skeletonDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(skeletonDir, "server.go"), []byte("package server\n"), cryptoutilSharedMagic.CacheFilePermissions))

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.NoError(t, err)
}

func TestCheckInDir_SkipArchivedService_Passes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	// Archived service has no healthcheck, but should be skipped.
	archivedDir := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SMProductName, "_old", cryptoutilSharedMagic.CMD_SERVER)
	require.NoError(t, os.MkdirAll(archivedDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(archivedDir, "server.go"), []byte("package server\n"), cryptoutilSharedMagic.CacheFilePermissions))

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.NoError(t, err)
}

func TestCheckInDir_NoServices_Passes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "internal", "apps"), cryptoutilSharedMagic.DirPermissions))
	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, os.ReadFile)
	require.NoError(t, err)
}

func TestCheckInDir_AbsolutePathError(t *testing.T) {
	t.Parallel()

	err := checkInDirWithAbs(newTestLogger(), ".", func(string) (string, error) {
		return "", fmt.Errorf("injected absolute path error")
	}, os.ReadDir, os.ReadFile)
	require.ErrorContains(t, err, "failed to resolve root dir")
	require.ErrorContains(t, err, "injected absolute path error")
}

func TestCheckInDir_ProductDirectoryReadError(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	appsDir := filepath.Join(tmp, "internal", "apps")
	productDir := filepath.Join(appsDir, "product")
	require.NoError(t, os.MkdirAll(productDir, cryptoutilSharedMagic.DirPermissions))

	products, err := os.ReadDir(appsDir)
	require.NoError(t, err)

	err = CheckInDir(newTestLogger(), tmp, func(path string) ([]os.DirEntry, error) {
		if path == appsDir {
			require.NoError(t, os.RemoveAll(productDir))

			return products, nil
		}

		return os.ReadDir(path)
	}, os.ReadFile)
	require.ErrorContains(t, err, "failed to discover services")
	require.ErrorContains(t, err, "read product dir product")
}

func TestCheckServiceHealth_PatternsFoundInSubdir(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	svcDir := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SMProductName, testServiceName)
	require.NoError(t, os.MkdirAll(svcDir, cryptoutilSharedMagic.DirPermissions))
	// Pattern in a non-server.go file (still in service dir).
	require.NoError(t, os.WriteFile(filepath.Join(svcDir, "routes.go"),
		[]byte("package sm\n// sets up livez and readyz\n"), cryptoutilSharedMagic.CacheFilePermissions))

	svc := serviceID{product: cryptoutilSharedMagic.SMProductName, service: testServiceName}
	violations, err := checkServiceHealth(svc, filepath.Join(tmp, "internal", "apps"), os.ReadFile)
	require.NoError(t, err)
	require.Empty(t, violations)
}

func TestCheckServiceHealth_IgnoresNonGoFiles(t *testing.T) {
	t.Parallel()

	appsDir := t.TempDir()
	svc := serviceID{product: cryptoutilSharedMagic.SMProductName, service: testServiceName}
	svcDir := filepath.Join(appsDir, svc.product, svc.service)
	require.NoError(t, os.MkdirAll(svcDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(svcDir, "routes.go"),
		[]byte("package sm\n// livez\n"), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(filepath.Join(svcDir, "notes.txt"),
		[]byte("readyz"), cryptoutilSharedMagic.CacheFilePermissions))

	violations, err := checkServiceHealth(svc, appsDir, os.ReadFile)
	require.NoError(t, err)
	require.Len(t, violations, 1)
	require.Contains(t, violations[0], `"readyz"`)
}

func TestCheckServiceHealth_SkipsNestedCheckout(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	svcDir := filepath.Join(tmp, "internal", "apps", cryptoutilSharedMagic.SMProductName, testServiceName)
	require.NoError(t, os.MkdirAll(svcDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(svcDir, "server.go"),
		[]byte("package sm\n// registers livez\n"), cryptoutilSharedMagic.CacheFilePermissions))

	nestedCheckout := filepath.Join(svcDir, "foreign")
	require.NoError(t, os.MkdirAll(nestedCheckout, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(nestedCheckout, cryptoutilSharedMagic.CICDExcludeDirGit), []byte("gitdir: elsewhere"),
		cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(filepath.Join(nestedCheckout, "routes.go"),
		[]byte("package foreign\n// registers readyz\n"), cryptoutilSharedMagic.CacheFilePermissions))

	svc := serviceID{product: cryptoutilSharedMagic.SMProductName, service: testServiceName}
	violations, err := checkServiceHealth(svc, filepath.Join(tmp, "internal", "apps"), os.ReadFile)
	require.NoError(t, err)
	require.Len(t, violations, 1)
	require.Contains(t, violations[0], `"readyz"`)
}

func TestCheckServiceHealth_MissingDirectory(t *testing.T) {
	t.Parallel()

	violations, err := checkServiceHealth(serviceID{product: cryptoutilSharedMagic.SMProductName, service: "missing"}, t.TempDir(), os.ReadFile)
	require.NoError(t, err)
	require.Len(t, violations, 2)
	require.Contains(t, violations[0], "missing health pattern")
	require.Contains(t, violations[1], "missing health pattern")
}

func TestDiscoverServices_EmptyAppsDir(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	services, err := discoverServices(tmp, os.ReadDir)
	require.NoError(t, err)
	require.Empty(t, services)
}

func TestDiscoverServices_NonDirFileInAppsDir_Skipped(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	appsDir := filepath.Join(tmp, "apps")
	require.NoError(t, os.MkdirAll(appsDir, cryptoutilSharedMagic.DirPermissions))
	// Create a FILE (not directory) directly in appsDir - triggers !p.IsDir() continue.
	require.NoError(t, os.WriteFile(filepath.Join(appsDir, "README.md"), []byte(cryptoutilSharedMagic.CICDExcludeDirDocs), cryptoutilSharedMagic.CacheFilePermissions))
	services, err := discoverServices(appsDir, os.ReadDir)
	require.NoError(t, err)
	require.Empty(t, services)
}

func TestDiscoverServices_NonDirFileInProductDir_Skipped(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	appsDir := filepath.Join(tmp, "apps")
	productDir := filepath.Join(appsDir, cryptoutilSharedMagic.SMProductName)
	require.NoError(t, os.MkdirAll(productDir, cryptoutilSharedMagic.DirPermissions))
	// Create a FILE (not directory) in the product dir - triggers !s.IsDir() continue.
	require.NoError(t, os.WriteFile(filepath.Join(productDir, "README.md"), []byte(cryptoutilSharedMagic.CICDExcludeDirDocs), cryptoutilSharedMagic.CacheFilePermissions))

	services, err := discoverServices(appsDir, os.ReadDir)
	require.NoError(t, err)
	require.Empty(t, services)
}

func TestDiscoverServices_ReadDirError(t *testing.T) {
	t.Parallel()

	err := CheckInDir(newTestLogger(), t.TempDir(), func(_ string) ([]os.DirEntry, error) {
		return nil, fmt.Errorf("injected readdir error")
	}, os.ReadFile)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to discover services")
}

func TestCheckServiceHealth_ReadFileError(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	mkServiceWithServer(t, tmp, cryptoutilSharedMagic.SMProductName, testServiceName)

	err := CheckInDir(newTestLogger(), tmp, os.ReadDir, func(_ string) ([]byte, error) {
		return nil, fmt.Errorf("injected read error")
	})
	require.ErrorContains(t, err, "failed to inspect health endpoints")
	require.ErrorContains(t, err, "injected read error")
}

func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get working directory: %w", err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}

		dir = parent
	}
}

// Sequential: uses os.Chdir (global process state, cannot run in parallel).
func TestCheck_Integration(t *testing.T) {
	root, err := findProjectRoot()
	if err != nil {
		t.Skip("Skipping - cannot find project root")
	}

	origDir, err := os.Getwd()
	require.NoError(t, err)

	require.NoError(t, os.Chdir(root))

	defer func() {
		require.NoError(t, os.Chdir(origDir))
	}()

	logger := cryptoutilCmdCicdCommon.NewLogger("test-health-endpoint-presence")

	err = Check(logger)
	require.NoError(t, err)
}
