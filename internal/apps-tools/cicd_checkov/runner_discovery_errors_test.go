// Copyright (c) 2025-2026 Justin Cranford.
package cicd_checkov

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const (
	testStageRoot              = "root"
	testSkipPath               = "--skip-path"
	testParent                 = ".."
	checkovSkipUploadFlag      = "--skip-results-upload"
	checkovSkipDownloadFlag    = "--skip-download"
	checkovIncludePoliciesFlag = "--include-all-checkov-policies"
	testSymlinksError          = "symlinks"
	testMissingPatternError    = "missing its pattern"
)

func TestDiscoverNestedGitRootsErrors(t *testing.T) {
	t.Parallel()

	const (
		walkStage     = "walk"
		entryStage    = "entry"
		relativeStage = "relative"
	)

	tests := []struct {
		name    string
		fail    string
		args    []string
		wantErr string
	}{
		{name: "bad root", fail: testStageRoot, wantErr: testSymlinksError},
		{name: "missing skip pattern", args: []string{testSkipPath}, wantErr: testMissingPatternError},
		{name: "invalid skip pattern", args: []string{"--skip-path=["}, wantErr: "compile Checkov"},
		{name: "walk error", fail: walkStage, wantErr: "walk nested Git"},
		{name: "entry error", fail: entryStage, wantErr: "discover nested Git"},
		{name: "relative path error", fail: relativeStage, wantErr: "resolve nested Git"},
		{name: "checkout inspection error", fail: "skip", wantErr: "inspect nested Git"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			directory := filepath.Join(root, "source")
			require.NoError(t, os.Mkdir(directory, 0o700))
			info, err := os.Stat(directory)
			require.NoError(t, err)

			if tc.fail == testStageRoot {
				root = filepath.Join(root, "missing")
			}

			injected := errors.New("injected discovery failure")
			_, err = discoverNestedGitRoots(root, tc.args,
				func(root string, visit fs.WalkDirFunc) error {
					switch tc.fail {
					case walkStage:
						return injected
					case entryStage:
						return visit(directory, nil, injected)
					default:
						return visit(filepath.Join(root, "source"), fs.FileInfoToDirEntry(info), nil)
					}
				},
				func(root, path string) (string, error) {
					if tc.fail == relativeStage {
						return "", injected
					}

					return filepath.Rel(root, path)
				},
				func(string, string, func(string) bool) (bool, error) {
					return false, injected
				},
			)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestDirectoryAndSkipPathArguments(t *testing.T) {
	t.Parallel()

	const (
		wrongDirectory = "must be ."
		second         = "second"
	)

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no arguments", wantErr: "requires directory-mode"},
		{name: "missing directory value", args: []string{testDirectoryFlag}, wantErr: "missing its path"},
		{name: "long equals directory", args: []string{"--directory=."}},
		{name: "short equals directory", args: []string{"-d=."}},
		{name: "long equals wrong directory", args: []string{"--directory=other"}, wantErr: wrongDirectory},
		{name: "short equals wrong directory", args: []string{"-d=other"}, wantErr: wrongDirectory},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeCheckovArguments(tc.args)
			if tc.wantErr == "" {
				require.NoError(t, err)
				require.Equal(t, tc.args, got)
			} else {
				require.ErrorContains(t, err, tc.wantErr)
			}
		})
	}

	skipTests := []struct {
		name    string
		args    []string
		want    []string
		wantErr string
	}{
		{name: "equals empty", args: []string{"--skip-path="}, wantErr: "must not be empty"},
		{name: "missing pattern", args: []string{testSkipPath}, wantErr: testMissingPatternError},
		{name: "empty pattern", args: []string{testSkipPath, ""}, wantErr: testMissingPatternError},
		{name: "mixed forms", args: []string{"--quiet=1", "--skip-path=first", testSkipPath, second}, want: []string{"first", second}},
	}
	for _, tc := range skipTests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := checkovSkipPathValues(tc.args)
			if tc.wantErr == "" {
				require.NoError(t, err)
				require.Equal(t, tc.want, got)
			} else {
				require.ErrorContains(t, err, tc.wantErr)
			}
		})
	}
}

func TestNestedExclusionBoundaries(t *testing.T) {
	t.Parallel()

	const relativeError = "must be relative"

	tests := []struct {
		name  string
		roots []string
		want  string
	}{
		{name: "parent", roots: []string{testParent}, want: relativeError},
		{name: "current root", roots: []string{testCurrentDirectory}, want: relativeError},
		{name: "absolute exclusion", roots: []string{t.TempDir()}, want: relativeError},
		{name: "parent subtree", roots: []string{filepath.Join(testParent, "outside")}, want: relativeError},
		{name: "oversize", roots: []string{strings.Repeat("x", maxNestedSkipPathPatternSize)}, want: "safe Checkov argument limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := appendLocalOnlyArguments([]string{testDirectoryFlag, testCurrentDirectory}, t.TempDir(), tc.roots)
			require.ErrorContains(t, err, tc.want)
		})
	}

	args := []string{testDirectoryFlag, testCurrentDirectory, checkovSkipUploadFlag, checkovSkipDownloadFlag, checkovIncludePoliciesFlag}
	got, err := appendLocalOnlyArguments(args, t.TempDir(), nil)
	require.NoError(t, err)
	require.Equal(t, args, got, "required flags must not be duplicated")
}

func TestFilesystemPathPatternRoots(t *testing.T) {
	t.Parallel()

	uncPattern := `\\\\host\\share\\folder`
	if runtime.GOOS == cryptoutilSharedMagic.OSNameWindows {
		uncPattern = `[\\/]{2}host[\\/]share[\\/]folder`
	}

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "filesystem root", path: string(os.PathSeparator), want: `[\\/]`},
		{name: "UNC root", path: `\\host\share\folder`, want: uncPattern},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, filesystemPathPattern(tc.path))
		})
	}
}
