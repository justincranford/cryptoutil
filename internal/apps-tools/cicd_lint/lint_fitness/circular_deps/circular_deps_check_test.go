// Copyright (c) 2025-2026 Justin Cranford.
package circular_deps

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheck_NoGoMod(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")

	// Check() reads go.mod from ".". Package test directory has no go.mod,
	// so Check() returns an error "failed to read go.mod".
	err := Check(logger)
	require.ErrorContains(t, err, "failed to read go.mod")
}

func TestCheck_FreshCheckFindsCircularDeps(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module testmod\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	stubGoListFn := func(_ context.Context, _ string) ([]byte, error) {
		return []byte("{\"ImportPath\": \"testmod/a\", \"Imports\": [\"testmod/b\"]}\n{\"ImportPath\": \"testmod/b\", \"Imports\": [\"testmod/a\"]}"), nil
	}

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circular-fresh")

	err := checkInDir(logger, tempDir, filepath.Join(tempDir, cryptoutilSharedMagic.CircularDepCacheFileName), stubGoListFn)
	require.ErrorContains(t, err, testCircularDependency)
}

func TestCheck_Integration(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example.com/circular-deps\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "main.go"), []byte("package main\n\nfunc main() {}\n"), cryptoutilSharedMagic.CacheFilePermissions))

	cacheFile := filepath.Join(t.TempDir(), cryptoutilSharedMagic.CircularDepCacheFileName)

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circulardeps")

	// First call: cache miss - performs actual check.
	err := checkInDir(logger, projectDir, cacheFile, listGoPackages)
	require.NoError(t, err, "Project should have no circular dependencies")

	// Second call: cache hit - uses cached result.
	err = checkInDir(logger, projectDir, cacheFile, listGoPackages)
	require.NoError(t, err, "Cached result should indicate no circular dependencies")
}

func TestCheck_CacheStates(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	goModPath := filepath.Join(projectDir, "go.mod")
	require.NoError(t, os.WriteFile(goModPath, []byte("module example.com/circular-deps\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	goModStat, err := os.Stat(goModPath)
	require.NoError(t, err)

	tests := []struct {
		name         string
		cache        cryptoutilSharedMagic.CircularDepCache
		wantErr      string
		wantGoList   int
		goModChanged bool
	}{
		{
			name:       "cached with circular deps",
			wantGoList: 0,
			cache: cryptoutilSharedMagic.CircularDepCache{
				LastCheck:       time.Now().UTC(),
				GoModModTime:    goModStat.ModTime(),
				HasCircularDeps: true,
				CircularDeps:    []string{testPkgAPkgBPkgA},
			},
			wantErr: "circular dependencies detected (cached)",
		},
		{
			name:       "expired cache triggers fresh check",
			wantGoList: 1,
			cache: cryptoutilSharedMagic.CircularDepCache{
				LastCheck:       time.Now().UTC().Add(-cryptoutilSharedMagic.CircularDepCacheValidDuration - time.Hour),
				GoModModTime:    goModStat.ModTime(),
				HasCircularDeps: false,
				CircularDeps:    []string{},
			},
		},
		{
			name:         "go.mod changed triggers fresh check",
			wantGoList:   1,
			goModChanged: true,
			cache: cryptoutilSharedMagic.CircularDepCache{
				LastCheck:       time.Now().UTC(),
				GoModModTime:    time.Now().UTC().Add(-time.Hour * cryptoutilSharedMagic.HoursPerDay * cryptoutilSharedMagic.TLSTestEndEntityCertValidity1Year),
				HasCircularDeps: false,
				CircularDeps:    []string{},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testDir := t.TempDir()
			testGoModPath := filepath.Join(testDir, "go.mod")
			require.NoError(t, os.WriteFile(testGoModPath, []byte("module example.com/circular-deps\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

			testGoModStat, err := os.Stat(testGoModPath)
			require.NoError(t, err)

			if tc.goModChanged {
				tc.cache.GoModModTime = testGoModStat.ModTime().Add(-time.Hour)
			} else {
				tc.cache.GoModModTime = testGoModStat.ModTime()
			}

			cacheFile := filepath.Join(testDir, cryptoutilSharedMagic.CircularDepCacheFileName)
			require.NoError(t, SaveCircularDepCache(cacheFile, tc.cache))

			logger := cryptoutilCmdCicdCommon.NewLogger("test-circulardeps")
			goListCalls := 0
			goListFn := func(_ context.Context, _ string) ([]byte, error) {
				goListCalls++

				return []byte("{\"ImportPath\": \"example.com/circular-deps\", \"Imports\": []}"), nil
			}

			err = checkInDir(logger, testDir, cacheFile, goListFn)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, tc.wantGoList, goListCalls)
		})
	}
}

func TestCheck_GoListError(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module testmodule\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test-circulardeps")
	goListFn := func(_ context.Context, _ string) ([]byte, error) {
		return nil, errors.New("injected go list failure")
	}

	err := checkInDir(logger, tempDir, filepath.Join(tempDir, cryptoutilSharedMagic.CircularDepCacheFileName), goListFn)
	require.ErrorContains(t, err, "failed to run go list")
	require.ErrorContains(t, err, "injected go list failure")
}

func TestCheck_SaveCacheError(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module testmod\n\ngo 1.21\n"), cryptoutilSharedMagic.CacheFilePermissions))

	// Create .cicd as a regular FILE (not dir) to make SaveCircularDepCache fail.
	require.NoError(t, os.WriteFile(filepath.Join(tempDir, cryptoutilSharedMagic.CICDOutputDir), []byte("blocker"), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	goListFn := func(_ context.Context, _ string) ([]byte, error) {
		return []byte("{\"ImportPath\": \"testmod\", \"Imports\": []}"), nil
	}

	// Check should succeed (no circular deps) but log a warning about failed cache save.
	err := checkInDir(logger, tempDir, filepath.Join(tempDir, cryptoutilSharedMagic.CircularDepCacheFileName), goListFn)
	require.NoError(t, err)
}
