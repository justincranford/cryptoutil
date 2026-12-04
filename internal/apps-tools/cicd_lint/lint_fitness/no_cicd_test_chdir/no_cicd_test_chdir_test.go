// Copyright (c) 2025-2026 Justin Cranford.
package no_cicd_test_chdir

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

	tests := []struct {
		name      string
		source    string
		wantError bool
	}{
		{name: "clean test", source: "package sample\nfunc TestClean() {}\n"},
		{name: "os chdir call", source: "package sample\nimport \"os\"\nfunc TestBad() { _ = os.Chdir(\".\") }\n", wantError: true},
		{name: "aliased os import", source: "package sample\nimport osPackage \"os\"\nfunc TestBad() { _ = osPackage.Chdir(\".\") }\n", wantError: true},
		{name: "comment and string", source: "package sample\n// os.Chdir(\".\")\nvar _ = \"os.Chdir(.)\"\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			filePath := filepath.Join(rootDir, filepath.FromSlash(requiredDirectory), "nested", "sample_test.go")
			require.NoError(t, os.MkdirAll(filepath.Dir(filePath), cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(filePath, []byte(tc.source), cryptoutilSharedMagic.FilePermissionsDefault))

			err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir)
			if tc.wantError {
				require.ErrorContains(t, err, "found 1 violation")

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestCheckInDir_RequiresCICDDirectory(t *testing.T) {
	t.Parallel()

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir())

	require.ErrorContains(t, err, "required directory")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name())))
}
