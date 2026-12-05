// Copyright (c) 2025-2026 Justin Cranford.
package no_magic_test_durations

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
		{name: "literal duration", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(2 * time.Second) }\n"},
		{name: "named duration", source: "package sample\nimport \"time\"\nconst testTimeoutDuration = 2 * time.Second\nfunc TestDelay(t *testing.T) { time.Sleep(testTimeoutDuration) }\n"},
		{name: "non-duration retry count", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(DefaultSidecarHealthCheckMaxRetries * time.Second) }\n", wantError: true},
		{name: "dot-imported duration", source: "package sample\nimport . \"time\"\nfunc TestDelay(t *testing.T) { Sleep(retries * Second) }\n", wantError: true},
		{name: "shadowed time import", source: "package sample\nimport \"time\"\nfunc TestDelay() { time := fake; time.Sleep(retries * time.Second) }\n"},
		{name: "dot-imported context timeout", source: "package sample\nimport (. \"time\"; . \"context\")\nfunc TestDelay() { _, _ = WithTimeout(Background(), retries * Second) }\n", wantError: true},
		{name: "seconds multiplied by milliseconds", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(IdentityDefaultIdleTimeoutSeconds * time.Millisecond) }\n", wantError: true},
		{name: "matching milliseconds", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(waitMilliseconds * time.Millisecond) }\n"},
		{name: "matching microseconds", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(waitMicroseconds * time.Microsecond) }\n"},
		{name: "matching nanoseconds", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(waitNanoseconds * time.Nanosecond) }\n"},
		{name: "milliseconds multiplied by seconds", source: "package sample\nimport \"time\"\nfunc TestDelay(t *testing.T) { time.Sleep(waitMilliseconds * time.Second) }\n", wantError: true},
		{name: "timeout argument", source: "package sample\nimport (\"context\"; \"time\")\nfunc TestDelay(t *testing.T) { _, _ = context.WithTimeout(context.Background(), JoseJADefaultMaxMaterials * time.Millisecond) }\n", wantError: true},
		{name: "comments and strings are ignored", source: "package sample\nimport \"time\"\n// time.Sleep(DefaultRetries * time.Second)\nvar _ = \"time.Sleep(DefaultRetries * time.Second)\"\n"},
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
