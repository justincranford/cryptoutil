// Copyright (c) 2025-2026 Justin Cranford.
package lint_go

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const testFirstLinterName = "first"

func TestLint(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := Lint(logger)

	require.Error(t, err, "Lint fails when go.mod not in current directory")
	require.Contains(t, err.Error(), "lint-go failed")
}

func TestLintWithLinters(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewQuietLogger("test-lint")

	tests := []struct {
		name    string
		linters []registeredLinter
		wantErr string
	}{
		{
			name: "all linters pass",
			linters: []registeredLinter{
				{name: testFirstLinterName, linter: func(_ *cryptoutilCmdCicdCommon.Logger) error { return nil }},
			},
		},
		{
			name: "one linter fails",
			linters: []registeredLinter{
				{name: testFirstLinterName, linter: func(_ *cryptoutilCmdCicdCommon.Logger) error { return fmt.Errorf("injected failure") }},
			},
			wantErr: "lint-go failed with 1 errors",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := lintWithLinters(logger, tc.linters)
			if tc.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestLintWithLinters_QuietFailure(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := cryptoutilCmdCicdCommon.NewQuietLoggerWithWriter("test-lint", &output)
	linters := []registeredLinter{
		{name: testFirstLinterName, linter: func(_ *cryptoutilCmdCicdCommon.Logger) error { return fmt.Errorf("sensitive diagnostic") }},
	}

	err := lintWithLinters(logger, linters)
	require.Error(t, err)
	require.Contains(t, output.String(), testFirstLinterName)
	require.NotContains(t, output.String(), "sensitive diagnostic")
}

// findProjectRoot finds the project root by looking for go.mod.
func findProjectRoot() (string, error) {
	// Start from current directory and walk up.
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get working directory: %w", err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached filesystem root.
			return "", os.ErrNotExist
		}

		dir = parent
	}
}

func removeGoWorkDir(output []byte) error {
	for _, line := range strings.Split(string(output), "\n") {
		if !strings.HasPrefix(line, "WORK=") {
			continue
		}

		workDir := strings.TrimSpace(strings.TrimPrefix(line, "WORK="))
		if !filepath.IsAbs(workDir) || !strings.HasPrefix(filepath.Base(workDir), "go-build") {
			return fmt.Errorf("unexpected Go work directory %q", workDir)
		}

		return os.RemoveAll(workDir)
	}

	return fmt.Errorf("Go command did not report its retained work directory")
}

func TestLint_Integration(t *testing.T) {
	t.Parallel()

	projectRoot, err := findProjectRoot()
	if err != nil {
		t.Skip("Skipping integration test - cannot find project root (no go.mod)")
	}

	cmd := exec.Command("go", cryptoutilSharedMagic.WorkflowSubCmdRun, "-work", "./cmd/cicd-lint", "lint-go")
	cmd.Dir = projectRoot

	output, err := cmd.CombinedOutput()
	require.NoError(t, removeGoWorkDir(output))

	require.NoError(t, err, "Project should pass all lint checks: %s", output)
}
