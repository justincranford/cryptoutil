// Copyright (c) 2025-2026 Justin Cranford.
package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

func TestInternalMain(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "help writes to stdout",
			args:       []string{cryptoutilSharedMagic.CICDCmdDirCicdLint, cryptoutilSharedMagic.CLIHelpFlag},
			wantStdout: "Usage:",
		},
		{
			name:       "unknown command writes to stderr",
			args:       []string{cryptoutilSharedMagic.CICDCmdDirCicdLint, "unknown-command"},
			wantCode:   1,
			wantStderr: "Unknown command: unknown-command",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				stdout strings.Builder
				stderr strings.Builder
			)

			gotCode := internalMain(tc.args, strings.NewReader(""), &stdout, &stderr)

			require.Equal(t, tc.wantCode, gotCode)

			if tc.wantStdout == "" {
				require.Empty(t, stdout.String())
			} else {
				require.Contains(t, stdout.String(), tc.wantStdout)
			}

			if tc.wantStderr == "" {
				require.Empty(t, stderr.String())
			} else {
				require.Contains(t, stderr.String(), tc.wantStderr)
			}
		})
	}
}
