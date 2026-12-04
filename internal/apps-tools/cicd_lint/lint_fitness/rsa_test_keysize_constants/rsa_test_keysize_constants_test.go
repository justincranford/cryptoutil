// Copyright (c) 2025-2026 Justin Cranford.
package rsa_test_keysize_constants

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
		{name: "named RSA constant", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize2048) }\n"},
		{name: "numeric literal", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, 2048) }\n", wantError: true},
		{name: "unrelated numeric constant", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { _, _ = rsa.GenerateKey(nil, cryptoutilSharedMagic.DefaultMetricsBatchSize) }\n", wantError: true},
		{name: "RSA key-size table", source: "package sample\nimport rsa \"crypto/rsa\"\nfunc TestKey(t *testing.T) { tests := []struct { keySize int }{{cryptoutilSharedMagic.RSAKeySize2048}}; for _, tc := range tests { _, _ = rsa.GenerateKey(nil, tc.keySize) } }\n"},
		{name: "comments and strings are ignored", source: "package sample\n// rsa.GenerateKey(nil, 2048)\nvar _ = \"rsa.GenerateKey(nil, 2048)\"\n"},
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
