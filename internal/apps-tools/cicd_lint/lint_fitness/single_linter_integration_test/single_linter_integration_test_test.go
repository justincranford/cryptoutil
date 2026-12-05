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

const (
	fixtureCheckInDir = "func CheckInDir(logger Logger, root string) {}"
	twoCheckCalls     = "func TestOne(t *testing.T) { Check(logger) }\nfunc TestTwo(t *testing.T) { Check(logger) }"
)

func TestCheckInDir(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
	require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))

	source := "package sample\nfunc TestFirstIntegration(t *testing.T) { Check(logger) }\nfunc TestSecondIntegration(t *testing.T) { Check(logger) }\n"
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte(source), cryptoutilSharedMagic.FilePermissionsDefault))

	checkSource := "package sample\nfunc Check(logger Logger) { root, err := FindProjectRoot(os.Getwd); CheckInDir(logger, root) }\n"
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample.go"), []byte(checkSource), cryptoutilSharedMagic.FilePermissionsDefault))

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

func TestCheckInDir_WorkspaceAndFixtureCalls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		production  string
		source      string
		wantFailure bool
	}{
		{
			name:        "workspace through helper",
			production:  fixtureCheckInDir,
			source:      "func scan(root string) { CheckInDir(logger, root) }\nfunc TestOne(t *testing.T) { root := findProjectRoot(t); scan(root) }\nfunc TestTwo(t *testing.T) { root := findProjectRoot(t); scan(root) }",
			wantFailure: true,
		},
		{
			name:        "workspace through Check wrapper",
			production:  "func Check(logger Logger) { root, err := FindProjectRoot(os.Getwd); CheckInDir(logger, root) }",
			source:      twoCheckCalls,
			wantFailure: true,
		},
		{
			name:       "Check limited to package directory",
			production: "func Check(logger Logger) { CheckInDir(logger, \".\") }",
			source:     twoCheckCalls,
		},
		{
			name:       "integration names with fixture directories",
			production: fixtureCheckInDir,
			source:     "func TestOneIntegration(t *testing.T) { CheckInDir(logger, t.TempDir()) }\nfunc TestTwoIntegration(t *testing.T) { CheckInDir(logger, t.TempDir()) }",
		},
		{
			name:       "unrelated receiver Check",
			production: "func Check(logger Logger) { root := findProjectRoot(t); CheckInDir(logger, root) }",
			source:     "func TestOne(t *testing.T) { object.Check() }\nfunc TestTwo(t *testing.T) { object.Check() }",
		},
		{
			name:       "workspace variable replaced by fixture",
			production: fixtureCheckInDir,
			source:     "func TestOne(t *testing.T) { root := findProjectRoot(t); root = t.TempDir(); CheckInDir(logger, root) }\nfunc TestTwo(t *testing.T) { root := findProjectRoot(t); root = t.TempDir(); CheckInDir(logger, root) }",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
			require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample.go"), []byte("package sample\n"+test.production), cryptoutilSharedMagic.FilePermissionsDefault))
			require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte("package sample\n"+test.source), cryptoutilSharedMagic.FilePermissionsDefault))

			err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir)
			if test.wantFailure {
				require.ErrorContains(t, err, "found 2 violation")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCheckInDir_ExternalPackageAlias(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
	require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))

	production := "package sample\n" + fixtureCheckInDir
	source := "package sample_test\nimport target \"cryptoutil/" + requiredDirectory + "/sample\"\n" +
		"func TestOne(t *testing.T) { root := findProjectRoot(t); target.CheckInDir(logger, root) }\n" +
		"func TestTwo(t *testing.T) { root := findProjectRoot(t); target.CheckInDir(logger, root) }"

	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample.go"), []byte(production), cryptoutilSharedMagic.FilePermissionsDefault))
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte(source), cryptoutilSharedMagic.FilePermissionsDefault))

	require.ErrorContains(t, CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir), "found 2 violation")
}

func TestCheckInDir_ReportsInvalidTestSource(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	linterDir := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "sample")
	require.NoError(t, os.MkdirAll(linterDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(linterDir, "sample_test.go"), []byte("package sample\nfunc broken("), cryptoutilSharedMagic.FilePermissionsDefault))

	require.ErrorContains(t, CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir), "found 1 violation")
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
