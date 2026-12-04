// Copyright (c) 2025-2026 Justin Cranford.
// Package no_postgres_in_non_e2e prevents production PostgreSQL provisioning in non-E2E tests.
// Unit tests and integration tests MUST use test_help_db.NewInMemorySQLiteDB() instead.
// PostgreSQL container entry points are allowed only in E2E tests, except the canceled-context
// checks in shared/container/container_error_paths_test.go.
// See ENG-HANDBOOK.md Section 10.3 Integration Testing Strategy (D19).
package no_postgres_in_non_e2e

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

// bannedPatterns contains lowercase patterns for prohibited PostgreSQL setup in non-E2E tests.
var bannedPatterns = []string{
	"postgres.runcontainer(",
	"postgres.run(",
	"postgresmodule.run(",
	".newpostgrestestcontainer(",
	".requirenewpostgrestestcontainer(",
	"startpostgres(",
	"provisiondatabase(",
}

// allowedSuffixes lists E2E files and the one canceled-context container test allowed to call PostgreSQL entry points.
var allowedSuffixes = []string{
	"_e2e_test.go",
	"/shared/container/container_error_paths_test.go",
	"/internal/apps-tools/cicd_lint/lint_fitness/no_postgres_in_non_e2e/no_postgres_in_non_e2e_test.go",
	"/internal/apps-tools/cicd_lint/lint_fitness/no_unit_test_real_db/no_unit_test_real_db_test.go",
}

// maxBuildTagLines is the number of header lines scanned for a //go:build e2e directive.
const maxBuildTagLines = 10

// Check walks all test files in "." and reports PostgreSQL container violations.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return CheckInDir(logger, ".")
}

// CheckInDir walks test files from rootDir and reports PostgreSQL container violations.
func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	logger.Log("Checking for PostgreSQL containers in non-E2E tests...")

	var testFiles []string

	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			shouldSkip, skipErr := cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir(rootDir, path)
			if skipErr != nil {
				return fmt.Errorf("inspect repository scan boundary: %w", skipErr)
			}

			if shouldSkip {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}

		normalized := filepath.ToSlash(path)

		for _, suffix := range allowedSuffixes {
			relativeSuffix := strings.TrimPrefix(suffix, "/")
			if strings.HasSuffix(normalized, suffix) || strings.TrimPrefix(normalized, "./") == relativeSuffix {
				return nil
			}
		}

		testFiles = append(testFiles, path)

		return nil
	})
	if err != nil {
		return fmt.Errorf("walking test files: %w", err)
	}

	return CheckFiles(logger, testFiles)
}

// CheckFiles checks the provided list of test files for PostgreSQL container violations.
func CheckFiles(logger *cryptoutilCmdCicdCommon.Logger, testFiles []string) error {
	if len(testFiles) == 0 {
		logger.Log("No non-E2E test files to check for PostgreSQL containers")

		return nil
	}

	totalViolations := 0

	for _, filePath := range testFiles {
		issues := CheckFile(filePath)

		if len(issues) > 0 {
			for _, issue := range issues {
				fmt.Fprintf(os.Stderr, "%s: %s\n", filePath, issue)
			}

			totalViolations += len(issues)
		}
	}

	if totalViolations > 0 {
		logger.Log(fmt.Sprintf("Found %d PostgreSQL container violation(s) in non-E2E tests", totalViolations))
		fmt.Fprintln(os.Stderr, "Use test_help_db.NewInMemorySQLiteDB() for unit/integration tests or place in _e2e_test.go files.")
		fmt.Fprintln(os.Stderr, "See ENG-HANDBOOK.md Section 10.3 Integration Testing Strategy (D19).")

		return fmt.Errorf("found %d PostgreSQL container violation(s) in non-E2E tests", totalViolations)
	}

	logger.Log("\u2705 No PostgreSQL containers found in non-E2E tests")

	return nil
}

// CheckFile scans a single file for banned PostgreSQL container patterns.
// Files with //go:build e2e tag are allowed to use PostgreSQL containers.
func CheckFile(filePath string) []string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return []string{fmt.Sprintf("error reading file: %v", err)}
	}

	if hasE2EBuildTag(string(content)) {
		return nil
	}

	var violations []string

	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	lineNum := 0

	for scanner.Scan() {
		lineNum++

		rawLine := scanner.Text()
		line := strings.ToLower(strings.TrimSpace(rawLine))

		// Skip comment lines.
		if strings.HasPrefix(line, "//") {
			continue
		}

		for _, pattern := range bannedPatterns {
			if strings.Contains(line, pattern) {
				violations = append(violations, fmt.Sprintf(
					"line %d: PostgreSQL container %q - use test_help_db.NewInMemorySQLiteDB() or place in _e2e_test.go",
					lineNum, rawLine))

				break
			}
		}
	}

	return violations
}

// hasE2EBuildTag checks the first maxBuildTagLines header lines for a //go:build e2e directive.
func hasE2EBuildTag(content string) bool {
	scanner := bufio.NewScanner(strings.NewReader(content))
	linesRead := 0

	for scanner.Scan() && linesRead < maxBuildTagLines {
		line := strings.TrimSpace(scanner.Text())

		if strings.HasPrefix(line, "//go:build") && strings.Contains(line, "e2e") {
			return true
		}

		linesRead++
	}

	return false
}
