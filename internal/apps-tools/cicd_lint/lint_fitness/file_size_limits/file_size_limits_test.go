// Copyright (c) 2025-2026 Justin Cranford.
package file_size_limits

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"

	"github.com/stretchr/testify/require"
)

const (
	testOpenErrorMessage                 = "open"
	testFilesystemWalkFailedErrorMessage = "filesystem walk failed"
)

func newTestLogger() *cryptoutilCmdCicdCommon.Logger {
	return cryptoutilCmdCicdCommon.NewLogger("test")
}

func makeLines(n int) string {
	if n <= 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("package foo")

	for line := 1; line < n; line++ {
		sb.WriteString("\n// line ")
		sb.WriteString(strings.Repeat("x", 1))
	}

	return sb.String()
}

func TestCheckInDir_LineThresholds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		lines      int
		wantOutput string
		wantError  string
	}{
		{name: "at soft limit", lines: 300},
		{name: "above soft limit", lines: 301, wantOutput: "WARN:  fixture.go (301 lines, 300 soft max)\n"},
		{name: "at hard limit", lines: 500, wantOutput: "WARN:  fixture.go (500 lines, 300 soft max)\n"},
		{name: "above hard limit", lines: 501, wantOutput: "ERROR: fixture.go (501 lines, 500 hard max)\n", wantError: "found 1 files exceeding hard limit (500 lines)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			source := makeLines(tc.lines)
			require.Len(t, strings.Split(source, "\n"), tc.lines, "fixture must contain exactly the expected physical lines")

			filePath := filepath.Join(rootDir, "fixture.go")
			require.NoError(t, os.WriteFile(filePath, []byte(source), cryptoutilSharedMagic.CacheFilePermissions))

			var output bytes.Buffer

			err := checkInDirWithDependencies(
				newTestLogger(),
				rootDir,
				filepath.Walk,
				cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir,
				countLines,
				&output,
			)
			if tc.wantError == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.wantError)
			}

			require.Equal(t, tc.wantOutput, output.String())

			if tc.lines == 300 {
				require.Empty(t, output.String())
			}
		})
	}
}

func TestCheckInDir_ExcludedFilesAndDirectories(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
	}{
		{name: "dot-generated suffix", path: "server.gen.go"},
		{name: "underscore-generated suffix", path: "server_gen.go"},
		{name: "API directory", path: filepath.Join("api", "models.go")},
		{name: "magic constants directory", path: filepath.Join("internal", "shared", "magic", "constants.go")},
		{name: "test file suffix", path: "server_test.go"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			filePath := filepath.Join(rootDir, tc.path)
			require.NoError(t, os.MkdirAll(filepath.Dir(filePath), cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(filePath, []byte(makeLines(501)), cryptoutilSharedMagic.CacheFilePermissions))

			var output bytes.Buffer

			err := checkInDirWithDependencies(
				newTestLogger(),
				rootDir,
				filepath.Walk,
				cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir,
				countLines,
				&output,
			)

			require.NoError(t, err)
			require.Empty(t, output.String(), "excluded fixture must not be reported")
		})
	}
}

func TestCheckInDir_MachineOwnedDirectories_Excluded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dirName string
	}{
		{name: "git", dirName: cryptoutilSharedMagic.CICDExcludeDirGit},
		{name: cryptoutilSharedMagic.CICDExcludeDirVendor, dirName: cryptoutilSharedMagic.CICDExcludeDirVendor},
		{name: cryptoutilSharedMagic.CICDExcludeDirTestOutput, dirName: cryptoutilSharedMagic.CICDExcludeDirTestOutput},
		{name: "Python virtual environment", dirName: cryptoutilSharedMagic.CICDExcludeDirVenv},
		{name: "Node.js dependencies", dirName: cryptoutilSharedMagic.CICDExcludeDirNodeModules},
		{name: "workflow reports", dirName: cryptoutilSharedMagic.CICDExcludeDirWorkflowReports},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			filePath := filepath.Join(rootDir, "nested", tc.dirName, "nested", "large.go")
			require.NoError(t, os.MkdirAll(filepath.Dir(filePath), cryptoutilSharedMagic.DirPermissions))
			require.NoError(t, os.WriteFile(filePath, []byte(makeLines(501)), cryptoutilSharedMagic.CacheFilePermissions))

			var output bytes.Buffer

			err := checkInDirWithDependencies(
				newTestLogger(),
				rootDir,
				filepath.Walk,
				cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir,
				countLines,
				&output,
			)

			require.NoError(t, err)
			require.Empty(t, output.String(), "excluded fixture must not be reported")
		})
	}
}

func TestShouldExclude_Various(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		wantExcl bool
	}{
		{name: "normal Go file", path: "internal/foo/bar.go"},
		{name: "dot-generated file", path: "api/server.gen.go", wantExcl: true},
		{name: "underscore-generated file", path: "internal/server_gen.go", wantExcl: true},
		{name: "test file", path: "foo_test.go", wantExcl: true},
		{name: "magic directory", path: "internal/shared/magic/constants.go", wantExcl: true},
		// vendor and api dirs are skipped at directory-walk level, not in shouldExclude.
		{name: "API directory (not excluded by shouldExclude)", path: "api/model/types.go"},
		{name: "vendor directory (not excluded by shouldExclude)", path: "vendor/github.com/foo.go"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := shouldExclude(tc.path)
			require.Equal(t, tc.wantExcl, got)
		})
	}
}

func TestCountLines(t *testing.T) {
	t.Parallel()

	injectedOpenError := errors.New("injected open error")
	tests := []struct {
		name         string
		content      string
		createFile   bool
		openFn       func(string) (io.ReadCloser, error)
		wantLines    int
		wantError    error
		wantErrorMsg string
	}{
		{name: "terminated lines", content: "line1\nline2\nline3\n", createFile: true, wantLines: 3},
		{name: "empty file", createFile: true},
		{name: "unterminated final line", content: "line1\nline2", createFile: true, wantLines: 2},
		{name: "missing file", wantError: fs.ErrNotExist, wantErrorMsg: testOpenErrorMessage},
		{name: "scanner token too long", content: strings.Repeat("x", 100_000), createFile: true, wantErrorMsg: "scanning file"},
		{
			name:         "injected open failure",
			openFn:       func(string) (io.ReadCloser, error) { return nil, injectedOpenError },
			wantError:    injectedOpenError,
			wantErrorMsg: testOpenErrorMessage,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			filePath := filepath.Join(t.TempDir(), "fixture.go")
			if tc.createFile {
				require.NoError(t, os.WriteFile(filePath, []byte(tc.content), cryptoutilSharedMagic.CacheFilePermissions))
			}

			var (
				lines int
				err   error
			)
			if tc.openFn == nil {
				lines, err = countLines(filePath)
			} else {
				lines, err = countLinesWithOpen(filePath, tc.openFn)
			}

			if tc.wantError != nil || tc.wantErrorMsg != "" {
				require.Error(t, err)

				if tc.wantError != nil {
					require.ErrorIs(t, err, tc.wantError)
				}

				if tc.wantErrorMsg != "" {
					require.ErrorContains(t, err, tc.wantErrorMsg)
				}

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantLines, lines)
		})
	}
}

func TestCheckInDir_PropagatesInjectedErrors(t *testing.T) {
	t.Parallel()

	walkError := errors.New("injected walk error")
	callbackError := errors.New("injected callback error")
	boundaryError := errors.New("injected boundary error")
	tests := []struct {
		name          string
		walkFn        func(string, filepath.WalkFunc) error
		shouldSkipDir func(string, string) (bool, error)
		prepare       func(*testing.T, string)
		wantError     error
		wantErrorMsg  string
	}{
		{
			name: "walk failure",
			walkFn: func(string, filepath.WalkFunc) error {
				return walkError
			},
			wantError:    walkError,
			wantErrorMsg: testFilesystemWalkFailedErrorMessage,
		},
		{
			name: "walk callback failure",
			walkFn: func(_ string, callback filepath.WalkFunc) error {
				return callback("bad/path", nil, callbackError)
			},
			wantError:    callbackError,
			wantErrorMsg: testFilesystemWalkFailedErrorMessage,
		},
		{
			name: "counting fails to open walked file",
			prepare: func(t *testing.T, root string) {
				infoPath := filepath.Join(root, "info.txt")
				require.NoError(t, os.WriteFile(infoPath, []byte("file info"), cryptoutilSharedMagic.CacheFilePermissions))
			},
			walkFn: func(root string, callback filepath.WalkFunc) error {
				info, err := os.Stat(filepath.Join(root, "info.txt"))
				if err != nil {
					return err
				}

				return callback(filepath.Join(root, "missing.go"), info, nil)
			},
			wantError:    fs.ErrNotExist,
			wantErrorMsg: "open",
		},
		{
			name: "repository boundary failure",
			shouldSkipDir: func(string, string) (bool, error) {
				return false, boundaryError
			},
			wantError:    boundaryError,
			wantErrorMsg: "inspect repository scan boundary",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			if tc.prepare != nil {
				tc.prepare(t, rootDir)
			}

			walkFn := tc.walkFn
			if walkFn == nil {
				walkFn = filepath.Walk
			}

			shouldSkipDir := tc.shouldSkipDir
			if shouldSkipDir == nil {
				shouldSkipDir = cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir
			}

			err := checkInDirWithDependencies(newTestLogger(), rootDir, walkFn, shouldSkipDir, countLines, io.Discard)

			require.ErrorIs(t, err, tc.wantError)
			require.ErrorContains(t, err, tc.wantErrorMsg)
		})
	}
}

type failingWriter struct {
	err error
}

func (writer failingWriter) Write([]byte) (int, error) {
	return 0, writer.err
}

func TestCheckInDir_ReportWriterError(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	filePath := filepath.Join(rootDir, "fixture.go")
	require.NoError(t, os.WriteFile(filePath, []byte(makeLines(301)), cryptoutilSharedMagic.CacheFilePermissions))

	injectedError := errors.New("injected report writer error")
	err := checkInDirWithDependencies(
		newTestLogger(),
		rootDir,
		filepath.Walk,
		cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir,
		countLines,
		failingWriter{err: injectedError},
	)

	require.ErrorIs(t, err, injectedError)
	require.ErrorContains(t, err, "report file size violations")
}
