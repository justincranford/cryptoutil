// Copyright (c) 2025-2026 Justin Cranford.
package no_expensive_rsa_test_keys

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
		{name: "2048-bit RSA", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize2048) }\n"},
		{name: "high-bit RSA without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize3072) }\n", wantError: true},
		{name: "high-bit RSA with probability gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { cryptoutilSharedUtilRandom.SkipByProbability(t, cryptoutilSharedMagic.TestProbTenth); _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize4096) }\n"},
		{name: "dynamic high-bit RSA without gate", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { keySize := cryptoutilSharedMagic.RSAKeySize4096; _, _ = rsa.GenerateKey(nil, keySize) }\n", wantError: true},
		{name: "comments and strings are ignored", source: "package sample\n// rsa.GenerateKey(nil, 4096)\nvar _ = \"rsa.GenerateKey(nil, 4096)\"\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			filePath := filepath.Join(rootDir, requiredDirectory, "sample_test.go")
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

func TestCheckInDir_RequiresInternalDirectory(t *testing.T) {
	t.Parallel()

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir())

	require.ErrorContains(t, err, "required directory")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name())))
}
