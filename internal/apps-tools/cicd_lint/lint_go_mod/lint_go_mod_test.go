// Copyright (c) 2025-2026 Justin Cranford.
package lint_go_mod

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

func TestLint_NoGoMod(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := LintInDir(logger, tmpDir)
	require.Error(t, err, "Lint should fail when no go.mod is present")
}

func TestLint_UpToDateGoMod(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()

	// Create minimal go.mod with no external dependencies (always up-to-date).
	goModContent := "module testmod\n\ngo 1.21\n"
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goModContent), cryptoutilSharedMagic.CacheFilePermissions))

	// Create empty go.sum (required by outdated_deps checker).
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "go.sum"), []byte(""), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test")

	err := LintInDir(logger, tmpDir)
	require.NoError(t, err, "Lint should succeed with up-to-date go.mod")
}
