// Copyright (c) 2025-2026 Justin Cranford.
package single_linter_integration_test

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheckInDir(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
	require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))

	source := "package sample\nfunc TestFirstIntegration(t *testing.T) { Check(logger) }\nfunc TestSecondIntegration(t *testing.T) { Check(logger) }\n"
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte(source), cryptoutilSharedMagic.FilePermissionsDefault))

	singleTestDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "single")
	require.NoError(t, os.MkdirAll(singleTestDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(singleTestDir, "single_test.go"), []byte("package single\nfunc TestCheck_Integration(t *testing.T) { CheckInDir(logger, rootDir) }\n"), cryptoutilSharedMagic.FilePermissionsDefault))

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir)

	require.ErrorContains(t, err, "found 2 violation")
}

func TestCheckInDir_IgnoresFixtureChecks(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
	require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))

	source := "package sample\nfunc TestCheckInDir(t *testing.T) { CheckInDir(logger, t.TempDir()) }\n"
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte(source), cryptoutilSharedMagic.FilePermissionsDefault))

	require.NoError(t, CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir))
}

func TestCheckInDir_RequiresFitnessDirectory(t *testing.T) {
	t.Parallel()

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir())

	require.ErrorContains(t, err, "required directory")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name())))
}
