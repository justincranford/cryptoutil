// Copyright (c) 2025-2026 Justin Cranford.
package lint_architecture_links

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestValidateCustomizationLink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(cryptoutilSharedMagic.CICDGithubInstructionsDir))
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "test.md"), []byte("# Heading\n## Heading\n###### Deep\n````markdown\n# Fenced\n```\n# Still Fenced\n````\n~~~\n# Tilde Fenced\n~~~\n## After Fence\n"), 0o600))

	source := filepath.Join(root, filepath.FromSlash(cryptoutilSharedMagic.CICDDocsHandbookPath))

	const invalidLink = "invalid link"

	const missingAnchor = "missing anchor"

	tests := []struct {
		name    string
		target  string
		wantErr string
	}{
		{name: "relative path", target: "../.github/instructions/test.md"},
		{name: "root path", target: "/.github/instructions/test.md#heading"},
		{name: "duplicate heading", target: "../.github/instructions/test.md#heading-1"},
		{name: "deep heading", target: "../.github/instructions/test.md#deep"},
		{name: "heading after fence", target: "../.github/instructions/test.md#after-fence"},
		{name: "fenced heading", target: "../.github/instructions/test.md#fenced", wantErr: missingAnchor},
		{name: "shorter fence does not close", target: "../.github/instructions/test.md#still-fenced", wantErr: missingAnchor},
		{name: "tilde fenced heading", target: "../.github/instructions/test.md#tilde-fenced", wantErr: missingAnchor},
		{name: "directory", target: "../.github/instructions/"},
		{name: "missing file", target: "../.github/instructions/missing.md", wantErr: invalidLink},
		{name: "incorrect relative path", target: ".github/instructions/test.md", wantErr: invalidLink},
		{name: "unresolved fragment", target: "../.github/instructions/test.md#missing", wantErr: missingAnchor},
		{name: "directory anchor", target: "../.github/instructions/#heading", wantErr: "anchor on a directory"},
		{name: "invalid escape", target: "../.github/instructions/%zz", wantErr: "invalid URL escape"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateCustomizationLink(root, source, tc.target, os.Stat, os.ReadFile)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestCheckHandbookCustomizationLinks(t *testing.T) {
	t.Parallel()

	root := findTestProjectRoot(t)
	tests := []struct {
		name      string
		content   string
		readErr   error
		wantErr   string
		secondErr string
	}{
		{name: "valid links", content: "[coding](../.github/instructions/03-01.coding.instructions.md)"},
		{name: "broken links aggregated", content: "[first](../.github/instructions/missing.md) [second](../.github/skills/missing.md)", wantErr: "missing.md", secondErr: ".github/skills/missing.md"},
		{name: "handbook read failure", readErr: errors.New("read failed"), wantErr: "read failed"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			logger := cryptoutilCmdCicdCommon.NewLogger("test")
			readFileFn := func(_ string) ([]byte, error) {
				return []byte(tc.content), tc.readErr
			}

			err := checkHandbookCustomizationLinks(logger, func() (string, error) { return root, nil }, os.Stat, readFileFn)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)

				if tc.secondErr != "" {
					require.ErrorContains(t, err, tc.secondErr)
				}

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestValidateCustomizationLink_ReadFailure(t *testing.T) {
	t.Parallel()

	root := findTestProjectRoot(t)
	source := filepath.Join(root, filepath.FromSlash(cryptoutilSharedMagic.CICDDocsHandbookPath))
	readFileFn := func(string) ([]byte, error) { return nil, fs.ErrPermission }

	err := validateCustomizationLink(root, source, "../.github/instructions/03-01.coding.instructions.md#coding", os.Stat, readFileFn)
	require.ErrorIs(t, err, fs.ErrPermission)
}
