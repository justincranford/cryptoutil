// Copyright (c) 2025-2026 Justin Cranford.
package lint_fitness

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

const testAlwaysOKLinterName = "always-ok"

func TestRegisteredLintersNotEmpty(t *testing.T) {
	t.Parallel()

	require.NotEmpty(t, registeredLinters, "At least one fitness linter must be registered")
}

// findProjectRoot finds the project root by looking for go.mod.
func findProjectRoot() (string, error) {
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

// TestLint_ErrorPropagation verifies that Lint aggregates and returns errors from failing linters.
//
// Sequential: mutates registeredLinters package-level state.
func TestLint_ErrorPropagation(t *testing.T) {
	origLinters := registeredLinters

	defer func() { registeredLinters = origLinters }()

	registeredLinters = []struct {
		name   string
		linter LinterFunc
	}{
		{testAlwaysOKLinterName, func(_ *cryptoutilCmdCicdCommon.Logger) error { return nil }},
		{"always-fail", func(_ *cryptoutilCmdCicdCommon.Logger) error { return fmt.Errorf("mock linter failure") }},
	}

	var output bytes.Buffer

	logger := cryptoutilCmdCicdCommon.NewQuietLoggerWithWriter("test-lint-fitness-error", &output)

	err := Lint(logger)
	require.Error(t, err, "Lint should return error when a linter fails")
	require.Contains(t, err.Error(), "lint-fitness failed with 1 errors")
	require.Contains(t, output.String(), "always-fail")
	require.NotContains(t, output.String(), "mock linter failure")
}

// Sequential: mutates registeredLinters package-level state.
func TestLint_Success(t *testing.T) {
	origLinters := registeredLinters

	defer func() { registeredLinters = origLinters }()

	registeredLinters = []struct {
		name   string
		linter LinterFunc
	}{
		{testAlwaysOKLinterName, func(_ *cryptoutilCmdCicdCommon.Logger) error { return nil }},
	}

	err := Lint(cryptoutilCmdCicdCommon.NewLogger("test-lint-fitness-success"))
	require.NoError(t, err)
}

func TestLint_Integration(t *testing.T) {
	t.Parallel()

	projectRoot, err := findProjectRoot()
	if err != nil {
		t.Skip("Skipping integration test - cannot find project root (no go.mod)")
	}

	cmd := exec.Command("go", cryptoutilSharedMagic.WorkflowSubCmdRun, "-work", "./cmd/cicd-lint", "lint-fitness")
	cmd.Dir = projectRoot
	output, err := cmd.CombinedOutput()
	require.NoError(t, removeGoWorkDir(output))
	require.NoError(t, err, "Project should pass all architecture fitness checks: %s", output)
}
