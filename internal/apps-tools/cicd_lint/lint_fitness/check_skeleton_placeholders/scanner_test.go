// Copyright (c) 2025-2026 Justin Cranford.
package check_skeleton_placeholders

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanFile_OversizedLine(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "long.go")
	writeFile(t, file, strings.Repeat("x", 70000)+"\n")

	violations, err := scanFile(file)
	require.Empty(t, violations)
	require.ErrorContains(t, err, "failed to scan file")
}
