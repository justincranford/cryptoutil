// Copyright (c) 2025-2026 Justin Cranford.
package function_var_redeclaration

import (
	"errors"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"

	"github.com/stretchr/testify/require"
)

func TestCheckInDir_RepositoryBoundaryError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	injected := errors.New("injected boundary error")
	err := checkInDirWithDependencies(
		cryptoutilCmdCicdCommon.NewLogger(t.Name()),
		root,
		filepath.Walk,
		func(string, string) (bool, error) { return false, injected },
	)
	require.ErrorIs(t, err, injected)
	require.ErrorContains(t, err, "inspect repository scan boundary")
}
