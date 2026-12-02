package docs_validation

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestValidateChunks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		archContent    string
		files          map[string]string // additional files.
		wantErr        bool
		wantMatched    int
		wantMismatched int
		wantMissing    int
		wantFileErrors int
	}{
		{
			name: testAllMatch,
			archContent: join(
				"# Arch",
				`<!-- @to-appendix as="chunk-a" appendixes="target.md" -->`,
				"Line alpha",
				"<!-- @/to-appendix -->",
			),
			files: map[string]string{
				testTargetMd: join(
					"# Target",
					`<!-- @from-eng-handbook as="chunk-a" -->`,
					"Line alpha",
					"<!-- @/from-eng-handbook -->",
				),
			},
			wantMatched: 1,
		},
		{
			name: testMismatch,
			archContent: join(
				`<!-- @to-appendix as="chunk-b" appendixes="target.md" -->`,
				"New content",
				"<!-- @/to-appendix -->",
			),
			files: map[string]string{
				testTargetMd: join(
					`<!-- @from-eng-handbook as="chunk-b" -->`,
					"Old content",
					"<!-- @/from-eng-handbook -->",
				),
			},
			wantMismatched: 1,
		},
		{
			name: "missing source block",
			archContent: join(
				`<!-- @to-appendix as="chunk-c" appendixes="target.md" -->`,
				"Content here",
				"<!-- @/to-appendix -->",
			),
			files:       map[string]string{testTargetMd: "# Just a heading\n"},
			wantMissing: 1,
		},
		{
			name: testFileNotFound,
			archContent: join(
				`<!-- @to-appendix as="chunk-d" appendixes="nonexistent.md" -->`,
				"Some content",
				"<!-- @/to-appendix -->",
			),
			wantFileErrors: 1,
		},
		{
			name:    "architecture missing",
			wantErr: true,
		},
		{
			name: "multiple blocks same file",
			archContent: join(
				`<!-- @to-appendix as="first" appendixes="multi.md" -->`,
				"First block",
				"<!-- @/to-appendix -->",
				"",
				`<!-- @to-appendix as="second" appendixes="multi.md" -->`,
				"Second block",
				"<!-- @/to-appendix -->",
			),
			files: map[string]string{
				"multi.md": join(
					`<!-- @from-eng-handbook as="first" -->`,
					"First block",
					"<!-- @/from-eng-handbook -->",
					`<!-- @from-eng-handbook as="second" -->`,
					"Second block",
					"<!-- @/from-eng-handbook -->",
				),
			},
			wantMatched: 2,
		},
		{
			name: "duplicate file not found counted per block",
			archContent: join(
				`<!-- @to-appendix as="aaa" appendixes="gone.md" -->`,
				"A content",
				"<!-- @/to-appendix -->",
				`<!-- @to-appendix as="bbb" appendixes="gone.md" -->`,
				"B content",
				"<!-- @/to-appendix -->",
			),
			wantFileErrors: 2,
		},
		{
			name: "multi-target matches both files",
			archContent: join(
				`<!-- @to-appendix as="multi" appendixes="first.md, second.md" -->`,
				"Multi content",
				"<!-- @/to-appendix -->",
			),
			files: map[string]string{
				"first.md": join(
					`<!-- @from-eng-handbook as="multi" -->`,
					"Multi content",
					"<!-- @/from-eng-handbook -->",
				),
				testSecondMd: join(
					`<!-- @from-eng-handbook as="multi" -->`,
					"Multi content",
					"<!-- @/from-eng-handbook -->",
				),
			},
			wantMatched: 2,
		},
		{
			name: "agent and skill targets ignored but instruction mismatch detected",
			archContent: join(
				`<!-- @to-appendix as="multi" appendixes=".github/agents/missing.agent.md, .github/skills/missing/SKILL.md, target.md" -->`,
				"Current content",
				"<!-- @/to-appendix -->",
			),
			files: map[string]string{
				testTargetMd: join(
					`<!-- @from-eng-handbook as="multi" -->`,
					"Stale content",
					"<!-- @/from-eng-handbook -->",
				),
			},
			wantMismatched: 1,
		},
		{
			name: "agent and skill targets with windows separators ignored",
			archContent: join(
				`<!-- @to-appendix as="only-agents" appendixes=".github\agents\missing.agent.md, .github\skills\missing\SKILL.md" -->`,
				"Content",
				"<!-- @/to-appendix -->",
			),
		},
		{
			name: "agent and skill targets with relative prefix ignored",
			archContent: join(
				`<!-- @to-appendix as="only-agents" appendixes="./.github/agents/missing.agent.md, ./.github/skills/missing/SKILL.md" -->`,
				"Content",
				"<!-- @/to-appendix -->",
			),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := make(map[string]string)
			for k, v := range tc.files {
				files[k] = v
			}

			if tc.archContent != "" {
				files[cryptoutilSharedMagic.CICDDocsHandbookPath] = tc.archContent
			}

			readFile := func(path string) ([]byte, error) {
				c, ok := files[path]
				if !ok {
					return nil, fmt.Errorf("file not found: %s", path)
				}

				return []byte(c), nil
			}

			result, err := ValidateChunks(".", readFile)
			if tc.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantMatched, result.Matched)
			require.Equal(t, tc.wantMismatched, result.Mismatched)
			require.Equal(t, tc.wantMissing, result.Missing)
			require.Equal(t, tc.wantFileErrors, result.FileErrors)
		})
	}
}

func TestFormatChunkResults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		result       *ChunkValidationResult
		wantContains []string
		wantExcludes []string
	}{
		{
			name: testAllMatch,
			result: &ChunkValidationResult{
				Results: []ChunkResult{{ChunkID: "a", Status: ChunkStatusMatch}, {ChunkID: "b", Status: ChunkStatusMatch}},
				Matched: 2,
			},
			wantContains: []string{"2 chunks, 2 matched, 0 mismatched", "All propagated chunks are in sync."},
			wantExcludes: []string{"STALE", cryptoutilSharedMagic.TestStatusFail, "FILE NOT FOUND", testMissingFromEngHandbookBlocks, "CONTENT MISMATCHES"},
		},
		{
			name: "with mismatch",
			result: &ChunkValidationResult{
				Results: []ChunkResult{{
					ChunkID: "stale-chunk", PropagateBlock: PropagateBlock{TargetFile: testTargetMd, LineNumber: toAppendixMatchGroups},
					SourceBlock: &SourceBlock{LineNumber: 4}, Status: ChunkStatusMismatch,
				}},
				Mismatched: 1,
			},
			wantContains: []string{"CONTENT MISMATCHES (1)", "STALE [stale-chunk]", cryptoutilSharedMagic.TaskFailed},
		},
		{
			name: "with missing",
			result: &ChunkValidationResult{
				Results: []ChunkResult{{
					ChunkID: testAbsent, PropagateBlock: PropagateBlock{TargetFile: testTargetMd, LineNumber: 2},
					Status: ChunkStatusMissing,
				}},
				Missing: 1,
			},
			wantContains: []string{testMissingFromEngHandbookBlocks1, cryptoutilSharedMagic.TestStatusFail + " [absent]"},
		},
		{
			name: "with file not found",
			result: &ChunkValidationResult{
				Results: []ChunkResult{{
					ChunkID: testGone, PropagateBlock: PropagateBlock{TargetFile: testMissingMd, LineNumber: toAppendixMatchGroups},
					Status: ChunkStatusFileNotFound,
				}},
				FileErrors: 1,
			},
			wantContains: []string{"FILE NOT FOUND (1)", cryptoutilSharedMagic.TestStatusFail + " [gone]"},
		},
		{
			name: "mixed issues",
			result: &ChunkValidationResult{
				Results: []ChunkResult{
					{ChunkID: "ok", Status: ChunkStatusMatch},
					{ChunkID: "stale", PropagateBlock: PropagateBlock{TargetFile: testTMd, LineNumber: 1}, SourceBlock: &SourceBlock{LineNumber: 2}, Status: ChunkStatusMismatch},
					{ChunkID: testAbsent, PropagateBlock: PropagateBlock{TargetFile: testTMd, LineNumber: toAppendixMatchGroups}, Status: ChunkStatusMissing},
					{ChunkID: testGone, PropagateBlock: PropagateBlock{TargetFile: "x.md", LineNumber: 4}, Status: ChunkStatusFileNotFound},
				},
				Matched: 1, Mismatched: 1, Missing: 1, FileErrors: 1,
			},
			wantContains: []string{"4 chunks", "1 matched", "1 mismatched", "1 missing", "1 file errors", cryptoutilSharedMagic.TaskFailed},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			output := FormatChunkResults(tc.result)

			for _, s := range tc.wantContains {
				require.Contains(t, output, s)
			}

			for _, s := range tc.wantExcludes {
				require.NotContains(t, output, s)
			}
		})
	}
}

func TestValidateChunksCommand_Integration(t *testing.T) {
	t.Parallel()

	rootDir := findChunksProjectRoot(t)

	var stdout, stderr bytes.Buffer

	exitCode := validateChunksWithRoot(rootDir, &stdout, &stderr)

	require.Equal(t, 0, exitCode, "validate-chunks should pass on real project: stderr=%s", stderr.String())
	require.Contains(t, stdout.String(), "chunks")
	require.Contains(t, stdout.String(), "All propagated chunks are in sync.")
	require.Empty(t, stderr.String())
}

func TestValidateChunksWithRoot_BadRoot(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	exitCode := validateChunksWithRoot("/nonexistent/path", &stdout, &stderr)

	require.Equal(t, 1, exitCode)
	require.NotEmpty(t, stderr.String())
}

func TestValidateChunksCommand_FindRootError(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	exitCode := validateChunksCommand(&stdout, &stderr, func() (string, error) {
		return "", fmt.Errorf("injected root error")
	})
	require.Equal(t, 1, exitCode)
	require.Contains(t, stderr.String(), "injected root error")
}

func TestValidateChunksCommand_Success(t *testing.T) {
	t.Parallel()

	root := findChunksProjectRoot(t)

	var stdout, stderr bytes.Buffer

	exitCode := validateChunksCommand(&stdout, &stderr, func() (string, error) {
		return root, nil
	})
	require.Equal(t, 0, exitCode, "validate-chunks should pass on real project: stderr=%s", stderr.String())
}

// join is a test helper to join lines with newlines.
func join(lines ...string) string {
	return strings.Join(lines, "\n")
}

// findChunksProjectRoot navigates upward from CWD to find go.mod.
func findChunksProjectRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find project root (go.mod)")
		}

		dir = parent
	}
}
