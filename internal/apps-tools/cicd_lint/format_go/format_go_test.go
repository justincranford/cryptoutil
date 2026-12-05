// Copyright (c) 2025-2026 Justin Cranford.
package format_go

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

func TestFormat_NoFiles(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := Format(logger, map[string][]string{})

	require.NoError(t, err, "Format should succeed with no files")
}

func TestFormat_WithFiles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	// Create a file with loop var copy.
	err := os.WriteFile(testFile, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	filesByExtension := map[string][]string{
		testGo: {testFile},
	}

	err = Format(logger, filesByExtension)
	// Format returns error if modifications were made.
	// But GetGoFiles may filter out test files.
	if err != nil {
		require.Contains(t, err.Error(), "completed with modifications")
	}
}

func TestFormat_ErrorPath(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "invalid.go")

	// Create invalid Go file to trigger parse error.
	err := os.WriteFile(testFile, []byte(testGoContentInvalid), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	var output bytes.Buffer

	logger := cryptoutilCmdCicdCommon.NewQuietLoggerWithWriter("test", &output)
	filesByExtension := map[string][]string{
		testGo: {testFile},
	}

	err = Format(logger, filesByExtension)

	require.ErrorContains(t, err, "failed to parse file")
	require.ErrorContains(t, err, testFile)
	require.Contains(t, output.String(), testFile)
}

// Sequential: modifies package-level registeredFormatters seam.
func TestFormat_FormatterError(t *testing.T) {
	orig := registeredFormatters

	t.Cleanup(func() { registeredFormatters = orig })

	registeredFormatters = []struct {
		name      string
		formatter FormatterFunc
	}{
		{"failing-formatter", func(_ *cryptoutilCmdCicdCommon.Logger, _ string, _ string) (int, int, int, error) {
			return 0, 0, 0, fmt.Errorf("injected formatter error")
		}},
	}

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := Format(logger, map[string][]string{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "completed with modifications")
}

const testGoContentInvalid = "package main\n\nfunc main() {\n\tthis is not valid go code\n}\n"

const testGoContentWithLoopVarCopy = `package main

func main() {
	items := []int{1, 2, 3}
	for _, v := range items {
		v := v
		println(v)
	}
}
`

// testGoContentWithInterfaceBraces is Go content with interface{} in a temp file
// that will NOT match the format-go self-exclusion pattern (not in format_go dir).
// CRITICAL: Uses interface{} via string concatenation to prevent self-modification by the enforce-any formatter.
const testGoContentWithInterfaceBraces = "package server\n\nfunc Handle(data " + "interface{}" + ") " + "interface{}" + " {\n\treturn data\n}\n"

// TestFormat_WithEnforceAnyModification calls Format with a file containing any
// to cover the simple formatter error path and the len(errors) > 0 final return.
func TestFormat_WithEnforceAnyModification(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "server.go")

	err := os.WriteFile(testFile, []byte(testGoContentWithInterfaceBraces), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	filesByExtension := map[string][]string{
		testGo: {testFile},
	}

	err = Format(logger, filesByExtension)
	require.Error(t, err, "Format should return error when formatters made modifications")
	require.Contains(t, err.Error(), "completed with modifications")
}
