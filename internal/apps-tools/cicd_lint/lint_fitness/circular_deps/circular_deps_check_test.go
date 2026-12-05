// Copyright (c) 2025-2026 Justin Cranford.
package circular_deps

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheck_NoGoMod(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")

	// Check() reads go.mod from ".". Package test directory has no go.mod,
	// so Check() returns an error "failed to read go.mod".
	err := Check(logger)
	require.ErrorContains(t, err, "failed to read go.mod")
}

func TestCheck_FreshCheckFindsCircularDeps(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module testmod\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	stubGoListFn := func(_ context.Context, _ string) ([]byte, error) {
		return []byte("{\"ImportPath\": \"testmod/a\", \"Imports\": [\"testmod/b\"]}\n{\"ImportPath\": \"testmod/b\", \"Imports\": [\"testmod/a\"]}"), nil
	}

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circular-fresh")

	err := checkInDir(logger, tempDir, stubGoListFn)
	require.ErrorContains(t, err, testCircularDependency)
}

func TestCheck_Integration(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example.com/circular-deps\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "main.go"), []byte("package main\n\nfunc main() {}\n"), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circulardeps")

	err := checkInDir(logger, projectDir, listGoPackages)
	require.NoError(t, err, "Project should have no circular dependencies")

	err = checkInDir(logger, projectDir, listGoPackages)
	require.NoError(t, err, "Repeated check should indicate no circular dependencies")
}

func TestCheck_SourceChangeDoesNotUseStaleCache(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example.com/circular-deps\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	for _, name := range []string{"a", "b"} {
		require.NoError(t, os.Mkdir(filepath.Join(projectDir, name), cryptoutilSharedMagic.CICDTempDirPermissions))
	}

	aFile := filepath.Join(projectDir, "a", "a.go")
	bFile := filepath.Join(projectDir, "b", "b.go")

	require.NoError(t, os.WriteFile(aFile, []byte("package a\nimport _ \"example.com/circular-deps/b\"\n"), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(bFile, []byte("package b\n"), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewQuietLogger("test")
	require.NoError(t, checkInDir(logger, projectDir, listGoPackages))
	require.NoError(t, os.WriteFile(bFile, []byte("package b\nimport _ \"example.com/circular-deps/a\"\n"), cryptoutilSharedMagic.CacheFilePermissions))

	err := checkInDir(logger, projectDir, listGoPackages)
	require.ErrorContains(t, err, "import cycle not allowed")
}

func TestCheck_GoListError(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module testmodule\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circulardeps")
	goListFn := func(_ context.Context, _ string) ([]byte, error) {
		return nil, errors.New("injected go list failure")
	}

	err := checkInDir(logger, tempDir, goListFn)
	require.ErrorContains(t, err, "failed to run go list")
	require.ErrorContains(t, err, "injected go list failure")
}
