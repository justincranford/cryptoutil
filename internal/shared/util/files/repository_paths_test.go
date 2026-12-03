// Copyright (c) 2025-2026 Justin Cranford.
package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRepositoryPathBoundaries(t *testing.T) {
	t.Parallel()

	require.False(t, isExcludedFSDirectory("repo", "repo", []string{"repo"}))
	require.Equal(t, "nested/file.go", fsRelativePath(".", "nested/file.go"))
	_, err := isNestedOSModulePackage(t.TempDir(), filepath.Join("relative", "package"), nil)
	require.ErrorContains(t, err, "failed to determine module-relative package path")
	_, _, err = shouldSkipDirectoryForFileListing(t.TempDir(), "relative", "relative", nil, false, os.Lstat)
	require.ErrorContains(t, err, "failed to determine relative path")
	root := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	nested, err := isNestedOSModulePackage(filepath.Join(root, "other"), root, nil)
	require.NoError(t, err)
	require.False(t, nested)
}
