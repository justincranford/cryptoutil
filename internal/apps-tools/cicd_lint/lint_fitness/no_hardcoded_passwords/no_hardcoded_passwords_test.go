// Copyright (c) 2025-2026 Justin Cranford.
package no_hardcoded_passwords

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"

	"github.com/stretchr/testify/require"
)

func TestEnforceHardcodedPasswords_NoFiles(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := CheckFiles(logger, []string{})

	require.NoError(t, err)
}

func TestEnforceHardcodedPasswords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fileContent string
		wantErr     bool
	}{
		{
			name: "valid_dynamic_password",
			fileContent: `package test

import (
	"testing"
	googleUuid "github.com/google/uuid"
)

func TestSomething(t *testing.T) {
	t.Parallel()
	password := googleUuid.NewV7().String()
	_ = password
}
`,
			wantErr: false,
		},
		{
			name: "invalid_hardcoded_password",
			fileContent: `package test

import "testing"

func TestSomething(t *testing.T) {
	t.Parallel()
	password := ` + `"test123"` + `
	_ = password
}
`,
			wantErr: true,
		},
		{
			name: "invalid_hardcoded_secret",
			fileContent: `package test

import "testing"

func TestSomething(t *testing.T) {
	t.Parallel()
	secret := "secret"
	_ = secret
}
`,
			wantErr: true,
		},
		{
			name: "no_passwords",
			fileContent: `package test

import "testing"

func TestSomething(t *testing.T) {
	t.Parallel()
	value := "some value"
	_ = value
}
`,
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			testFile := filepath.Join(tmpDir, "test_test.go")
			err := os.WriteFile(testFile, []byte(tc.fileContent), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			logger := cryptoutilCmdCicdCommon.NewLogger("test")
			testFiles := []string{testFile}

			err = CheckFiles(logger, testFiles)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCheckHardcodedPasswords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fileContent string
		wantIssues  bool
	}{
		{
			name:        "hardcoded_password",
			fileContent: `password := ` + `"test123"`,
			wantIssues:  true,
		},
		{
			name:        "hardcoded_password_alt",
			fileContent: `password := ` + `"password"`,
			wantIssues:  true,
		},
		{
			name:        "hardcoded_secret",
			fileContent: `secret := "secret"`,
			wantIssues:  true,
		},
		{
			name:        "no_hardcoded",
			fileContent: `value := "other value"`,
			wantIssues:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			testFile := filepath.Join(tmpDir, "test_test.go")
			err := os.WriteFile(testFile, []byte(tc.fileContent), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			issues := CheckHardcodedPasswords(testFile)

			if tc.wantIssues {
				require.NotEmpty(t, issues)
			} else {
				require.Empty(t, issues)
			}
		})
	}
}

func TestCheckHardcodedPasswords_ReadFileError(t *testing.T) {
	t.Parallel()

	issues := CheckHardcodedPasswords("/nonexistent/path/that/does/not/exist_test.go")
	require.NotEmpty(t, issues)
	require.Contains(t, issues[0], "Error reading file")
}

func TestCheck_SkipsNestedCheckoutAndFindsViolationsOutside(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	nestedCheckoutDir := filepath.Join(rootDir, "ordinary-named-checkout")
	require.NoError(t, os.MkdirAll(nestedCheckoutDir, 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(nestedCheckoutDir, cryptoutilSharedMagic.CICDExcludeDirGit),
		[]byte("gitdir: ../.git/worktrees/ordinary-named-checkout"),
		cryptoutilSharedMagic.CacheFilePermissions,
	))

	hardcodedPasswordTest := []byte(`package fixture

func TestContainsHardcodedPassword() {
	password := "test123"
	_ = password
}
`)
	require.NoError(t, os.WriteFile(
		filepath.Join(nestedCheckoutDir, "nested_test.go"),
		hardcodedPasswordTest,
		cryptoutilSharedMagic.CacheFilePermissions,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(rootDir, "source_test.go"),
		hardcodedPasswordTest,
		cryptoutilSharedMagic.CacheFilePermissions,
	))

	err := checkWithWalkDirFn(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir, filepath.WalkDir)

	require.ErrorContains(t, err, "found 1 hardcoded password violations")
}

func TestCheck_ScansSelectedWorktreeRoots(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: cryptoutilSharedMagic.CICDExcludeDirDotWorktree},
		{name: cryptoutilSharedMagic.CICDExcludeDirWorktree},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := filepath.Join(t.TempDir(), tc.name)
			require.NoError(t, os.MkdirAll(rootDir, 0o700))
			require.NoError(t, os.WriteFile(
				filepath.Join(rootDir, "source_test.go"),
				[]byte(`password := "test123"`),
				cryptoutilSharedMagic.CacheFilePermissions,
			))

			err := checkWithWalkDirFn(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir, filepath.WalkDir)

			require.ErrorContains(t, err, "found 1 hardcoded password violations")
		})
	}
}

func TestCheck_WalkError(t *testing.T) {
	t.Parallel()

	walkErr := errors.New("injected walk error")
	err := checkWithWalkDirFn(cryptoutilCmdCicdCommon.NewLogger("test"), ".", func(root string, walkFn fs.WalkDirFunc) error {
		return walkFn(root, nil, walkErr)
	})
	require.ErrorIs(t, err, walkErr)
	require.ErrorContains(t, err, "walking test files")
}

func TestCheck_RepositoryBoundaryError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	info, err := os.Stat(root)
	require.NoError(t, err)

	err = checkWithWalkDirFn(cryptoutilCmdCicdCommon.NewLogger("test"), root, func(_ string, walkFn fs.WalkDirFunc) error {
		return walkFn(filepath.Join(root, "bad\x00directory"), fs.FileInfoToDirEntry(info), nil)
	})
	require.ErrorContains(t, err, "inspect repository scan boundary")
}

func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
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

	logger := cryptoutilCmdCicdCommon.NewLogger("test-no-hardcoded-passwords")

	err = Check(logger)
	require.NoError(t, err)
}
