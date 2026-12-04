// Copyright (c) 2025-2026 Justin Cranford.
package lint_gotest_test_sleep

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheck_NoFiles(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check(cryptoutilCmdCicdCommon.NewLogger(t.Name()), []string{}))
}

func TestCheck(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fileName    string
		fileContent string
		wantErr     bool
	}{
		{
			name:     "no violation channel sync",
			fileName: testHandlerTestGo,
			fileContent: `package test

import "testing"

func TestSync(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	close(done)
	<-done
}
`,
		},
		{
			name:     "violation time sleep",
			fileName: testHandlerTestGo,
			fileContent: `package test

import (
	"testing"
	"time"
)

func TestBad(t *testing.T) {
	t.Parallel()
	time.Sleep(100 * time.Millisecond)
}
`,
			wantErr: true,
		},
		{
			name:     testExemptCertificateServerUtil,
			fileName: testCertificateServerUtilPath,
			fileContent: `package test

import "time"

func TestListenerBackoff(t *testing.T) {
	time.Sleep(time.Second)
}
`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testFile := filepath.Join(t.TempDir(), filepath.FromSlash(tc.fileName))
			require.NoError(t, os.MkdirAll(filepath.Dir(testFile), cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(testFile, []byte(tc.fileContent), cryptoutilSharedMagic.CacheFilePermissions))

			err := Check(cryptoutilCmdCicdCommon.NewLogger(t.Name()), []string{testFile})
			if tc.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestCheckTestSleepUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fileContent string
		wantIssues  bool
	}{
		{name: "time sleep violation", fileContent: "time.Sleep(100 * time.Millisecond)\n", wantIssues: true},
		{name: "time now no violation", fileContent: "now := time.Now()\n"},
		{name: "time after no violation", fileContent: "<-time.After(time.Second)\n"},
		{name: "multiple violations", fileContent: "time.Sleep(100 * time.Millisecond)\ndoSomething()\ntime.Sleep(200 * time.Millisecond)\n", wantIssues: true},
		{name: "empty file"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testFile := filepath.Join(t.TempDir(), "example_test.go")
			require.NoError(t, os.WriteFile(testFile, []byte(tc.fileContent), cryptoutilSharedMagic.CacheFilePermissions))

			issues := CheckTestSleepUsage(testFile)
			if tc.wantIssues {
				require.NotEmpty(t, issues)

				return
			}

			require.Empty(t, issues)
		})
	}
}

func TestCheckTestSleepUsage_ReadError(t *testing.T) {
	t.Parallel()

	issues := CheckTestSleepUsage("/nonexistent/path/test_test.go")

	require.NotEmpty(t, issues)
	require.Contains(t, issues[0], "Error reading file")
}

func TestIsExemptedFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filePath string
		want     bool
	}{
		{
			name:     testExemptCertificateServerUtil,
			filePath: testCertificateServerUtilPath,
			want:     true,
		},
		{
			name:     "certificate test outside allowlist",
			filePath: "/internal/shared/crypto/certificate/cert_test.go",
		},
		{
			name:     "former broad rate limiter exemption",
			filePath: "/internal/apps/sm-kms/rate_limiter_test.go",
		},
		{
			name:     "other path with same basename",
			filePath: "/internal/apps/sm-kms/certificates_server_util_test.go",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, isExemptedFile(tc.filePath))
		})
	}
}
