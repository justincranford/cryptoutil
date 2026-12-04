// Copyright (c) 2025-2026 Justin Cranford.
package no_production_hasher_in_tests

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const (
	hashServiceSource   = "package sample\ntype Service struct { hashPasswordFn func(string) (string, error) }\n"
	verifyServiceSource = "package sample\ntype Service struct { verifyPasswordFn func(string, string) (bool, bool, error) }\n"
	hashTestSource      = "package sample\nfunc TestHash(t *testing.T) { service.HashPassword(\"secret\") }\n"
	verifyTestSource    = "package sample\nfunc TestVerify(t *testing.T) { service.VerifyPassword(\"secret\", \"hash\") }\n"
)

func TestCheckInDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		production string
		test       string
		wantError  bool
	}{
		{
			name:       "production call without injection",
			production: hashServiceSource,
			test:       hashTestSource,
			wantError:  true,
		},
		{
			name:       "injected test hasher",
			production: hashServiceSource,
			test:       "package sample\nfunc TestHash(t *testing.T) { service.hashPasswordFn = fastHashPassword; service.HashPassword(\"secret\") }\n",
		},
		{
			name:       "test authenticator factory",
			production: hashServiceSource,
			test:       "package sample\nfunc TestHash(t *testing.T) { service := newTestUsernamePasswordAuthenticator(); service.HashPassword(\"secret\") }\n",
		},
		{
			name:       "service without hasher seam",
			production: "package sample\ntype Service struct { value string }\n",
			test:       hashTestSource,
		},
		{
			name:       "production wiring test",
			production: verifyServiceSource,
			test:       "package sample\nfunc TestProductionHasherWiring(t *testing.T) { service.VerifyPassword(\"secret\", \"hash\") }\n",
		},
		{
			name:       "verify call without injection",
			production: verifyServiceSource,
			test:       verifyTestSource,
			wantError:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			packageDir := filepath.Join(rootDir, requiredDirectory, "sample")
			require.NoError(t, os.MkdirAll(packageDir, cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(filepath.Join(packageDir, "service.go"), []byte(tc.production), cryptoutilSharedMagic.FilePermissionsDefault))
			require.NoError(t, os.WriteFile(filepath.Join(packageDir, "service_test.go"), []byte(tc.test), cryptoutilSharedMagic.FilePermissionsDefault))

			err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir)
			if tc.wantError {
				require.ErrorContains(t, err, "found 1 violation")

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestCheckInDir_RequiresAppsDirectory(t *testing.T) {
	t.Parallel()

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir())

	require.ErrorContains(t, err, "required directory")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name())))
}
