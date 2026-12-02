// Copyright (c) 2025-2026 Justin Cranford.
package docs_validation

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestComputeFileCoverage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		content       string
		wantTotal     int
		wantCovered   int
		wantHasSource bool
	}{
		{
			name:          "no source blocks",
			content:       "line 1\nline 2\nline 3",
			wantTotal:     toAppendixMatchGroups,
			wantCovered:   0,
			wantHasSource: false,
		},
		{
			name:          "single source block",
			content:       "<!-- @from-eng-handbook as=\"chunk\" -->\ncontent\n<!-- @/from-eng-handbook -->",
			wantTotal:     toAppendixMatchGroups,
			wantCovered:   toAppendixMatchGroups,
			wantHasSource: true,
		},
		{
			name:          "multiple source blocks",
			content:       "<!-- @from-eng-handbook as=\"a\" -->\n<!-- @/from-eng-handbook -->\n<!-- @from-eng-handbook as=\"b\" -->\n<!-- @/from-eng-handbook -->",
			wantTotal:     4,
			wantCovered:   4,
			wantHasSource: true,
		},
		{
			name:          testEmptyFile,
			content:       "",
			wantTotal:     1,
			wantCovered:   0,
			wantHasSource: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fc := computeFileCoverage("test.md", tc.content)

			require.Equal(t, tc.wantTotal, fc.TotalLines)
			require.Equal(t, tc.wantCovered, fc.CoveredLines)
			require.Equal(t, tc.wantHasSource, fc.HasSource)
		})
	}
}

func TestComputeCoverage(t *testing.T) {
	t.Parallel()

	const unpropagatedContent = "not covered"

	tests := []struct {
		name           string
		files          map[string]string
		wantTotalFiles int
		wantCovered    int
		wantZeroCount  int
	}{
		{
			name: "mixed coverage",
			files: map[string]string{
				cryptoutilSharedMagic.CICDCopilotInstructionsFile: "plain text only\nno source blocks",
				testGithubInstructions01InstructionsMd:            "before\n<!-- @from-eng-handbook as=\"x\" -->\ncontent\n<!-- @/from-eng-handbook -->\nafter",
			},
			wantTotalFiles: 2,
			wantCovered:    1,
			wantZeroCount:  1,
		},
		{
			name: "all covered",
			files: map[string]string{
				testGithubInstructions01InstructionsMd: "<!-- @from-eng-handbook as=\"x\" -->\nline\n<!-- @/from-eng-handbook -->",
				".github/agents/example.agent.md":      unpropagatedContent,
				".github/skills/example/SKILL.md":      unpropagatedContent,
			},
			wantTotalFiles: 1,
			wantCovered:    1,
			wantZeroCount:  0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Create a temp directory structure.
			rootDir := t.TempDir()

			for relPath, content := range tc.files {
				fullPath := rootDir + "/" + relPath
				dir := fullPath[:strings.LastIndex(fullPath, "/")]
				require.NoError(t, os.MkdirAll(dir, 0o700))
				require.NoError(t, os.WriteFile(fullPath, []byte(content), cryptoutilSharedMagic.FilePermissionsDefault))
			}

			readFile := rootedReadFile(rootDir)
			result, err := ComputeCoverage(rootDir, readFile)

			require.NoError(t, err)
			require.Equal(t, tc.wantTotalFiles, result.TotalFiles)
			require.Equal(t, tc.wantCovered, result.CoveredFiles)
			require.Len(t, result.ZeroCoverageFiles, tc.wantZeroCount)
		})
	}
}

func TestFormatCoverageResults(t *testing.T) {
	t.Parallel()

	result := &PropagationCoverageResult{
		TotalFiles:        toAppendixMatchGroups,
		CoveredFiles:      2,
		ZeroCoverageFiles: []string{".github/agents/test.agent.md"},
		TotalLines:        4,
		CoveredLines:      1,
	}

	report := FormatCoverageResults(result)

	require.Contains(t, report, "FILE COVERAGE: 2/3 files have @from-eng-handbook blocks (67%)")
	require.Contains(t, report, "LINE COVERAGE: 1/4 lines inside @from-eng-handbook blocks (25%)")
	require.Contains(t, report, "ZERO COVERAGE FILES (1)")
	require.Contains(t, report, ".github/agents/test.agent.md")
	require.Contains(t, report, "67% file coverage")
	require.Contains(t, report, "25% line coverage")
}

func TestFormatCoverageResults_NoCoverage(t *testing.T) {
	t.Parallel()

	result := &PropagationCoverageResult{
		TotalFiles:        2,
		CoveredFiles:      0,
		ZeroCoverageFiles: []string{testFileA, testFileB},
		TotalLines:        4,
		CoveredLines:      0,
	}

	report := FormatCoverageResults(result)

	require.Contains(t, report, "FILE COVERAGE: 0/2 files have @from-eng-handbook blocks (0%)")
	require.Contains(t, report, "LINE COVERAGE: 0/4 lines inside @from-eng-handbook blocks (0%)")
	require.Contains(t, report, "ZERO COVERAGE FILES (2)")
}

func TestFormatCoverageResults_EmptyInput(t *testing.T) {
	t.Parallel()

	result := &PropagationCoverageResult{}
	report := FormatCoverageResults(result)

	require.Contains(t, report, "0/0 files")
	require.Contains(t, report, "0% file coverage")
	require.NotContains(t, report, "ZERO COVERAGE FILES", "empty result must not print zero-coverage section")
}

func TestPercentage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		covered  int
		total    int
		expected float64
	}{
		{name: testZeroTotal, covered: 0, total: 0, expected: 0},
		{name: testFullCoverage, covered: 1, total: 1, expected: cryptoutilSharedMagic.PercentageBasis100},
		{name: "half coverage", covered: 1, total: 2, expected: cryptoutilSharedMagic.PercentageBasis100 / 2},
		{name: "zero covered", covered: 0, total: 1, expected: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := percentage(tc.covered, tc.total)
			require.InDelta(t, tc.expected, result, cryptoutilSharedMagic.Tolerance1Percent)
		})
	}
}

func TestPropagationCoverageCommand_RootError(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	exitCode := propagationCoverageCommand(&stdout, &stderr, func() (string, error) {
		return "", fmt.Errorf("injected root error")
	})

	require.Equal(t, 1, exitCode)
	require.Contains(t, stderr.String(), "injected root error")
}

func TestPropagationCoverageCommand_Integration(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()

	// Create instruction file with @from-eng-handbook block.
	instrDir := rootDir + "/.github/instructions"
	require.NoError(t, os.MkdirAll(instrDir, 0o700))
	require.NoError(t, os.WriteFile(instrDir+"/01.instructions.md", []byte("before\n<!-- @from-eng-handbook as=\"chunk\" -->\nline\n<!-- @/from-eng-handbook -->\nafter"), cryptoutilSharedMagic.FilePermissionsDefault))

	var stdout, stderr bytes.Buffer

	exitCode := propagationCoverageCommand(&stdout, &stderr, func() (string, error) {
		return rootDir, nil
	})

	require.Equal(t, 0, exitCode)
	require.Contains(t, stdout.String(), "Propagation Coverage Report")
	require.Contains(t, stdout.String(), "1/1 files")
}
