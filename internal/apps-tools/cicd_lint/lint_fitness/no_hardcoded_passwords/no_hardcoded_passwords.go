// Copyright (c) 2025-2026 Justin Cranford.
// Package no_hardcoded_passwords enforces that tests do not contain hardcoded passwords.
package no_hardcoded_passwords

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintGoTestCommon "cryptoutil/internal/apps-tools/cicd_lint/lint_gotest/common"
)

// enforceHardcodedPasswords enforces that tests don't contain hardcoded passwords.
func CheckFiles(logger *cryptoutilCmdCicdCommon.Logger, testFiles []string) error {
	logger.Log("Enforcing no hardcoded passwords in tests...")

	filteredTestFiles := lintGoTestCommon.FilterExcludedTestFiles(testFiles)

	if len(filteredTestFiles) == 0 {
		logger.Log("Hardcoded password enforcement completed (no test files)")

		return nil
	}

	logger.Log(fmt.Sprintf("Found %d test files to check for hardcoded passwords", len(filteredTestFiles)))

	totalIssues := 0

	for _, filePath := range filteredTestFiles {
		issues := CheckHardcodedPasswords(filePath)

		if len(issues) > 0 {
			fmt.Fprintf(os.Stderr, "%s:\n", filePath)

			for _, issue := range issues {
				fmt.Fprintf(os.Stderr, "  - %s\n", issue)
			}

			totalIssues += len(issues)
		}
	}

	if totalIssues > 0 {
		logger.Log(fmt.Sprintf("Found %d hardcoded password violations", totalIssues))
		fmt.Fprintln(os.Stderr, "Please use dynamic passwords: password := googleUuid.NewV7().String()")

		return fmt.Errorf("found %d hardcoded password violations", totalIssues)
	}

	logger.LogWithPrefix("no-hardcoded-passwords", "✅ No hardcoded passwords found in tests")

	logger.Log("Hardcoded password enforcement completed")

	return nil
}

// hardcodedPasswordPatterns matches common hardcoded password patterns.
var hardcodedPasswordPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)password\s*[:=]+\s*["'](?:test123|password|secret|admin|12345|qwerty|letmein|welcome|passw0rd)["']`),
	regexp.MustCompile(`(?i)secret\s*[:=]+\s*["'](?:test|secret|admin|12345|mysecret)["']`),
	regexp.MustCompile(`(?i)apiKey\s*[:=]+\s*["'](?:test|secret|12345|sk-test)["']`),
}

// checkHardcodedPasswords checks a test file for hardcoded passwords.
func CheckHardcodedPasswords(filePath string) []string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return []string{fmt.Sprintf("Error reading file: %v", err)}
	}

	var issues []string

	contentStr := string(content)

	for _, pattern := range hardcodedPasswordPatterns {
		if pattern.MatchString(contentStr) {
			matches := pattern.FindAllString(contentStr, -1)
			issues = append(issues, fmt.Sprintf("Found %d instances of hardcoded passwords - use uuid.NewV7().String() instead", len(matches)))
		}
	}

	return issues
}

// Check runs the linter by discovering all _test.go files in the repository.
// Returns an error if any violations are found.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return checkWithWalkDirFn(logger, ".", filepath.WalkDir)
}

func checkWithWalkDirFn(logger *cryptoutilCmdCicdCommon.Logger, rootDir string, walkDirFn func(string, fs.WalkDirFunc) error) error {
	return checkWithWalkDirDependencies(logger, rootDir, walkDirFn, cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir)
}

func checkWithWalkDirDependencies(
	logger *cryptoutilCmdCicdCommon.Logger,
	rootDir string,
	walkDirFn func(string, fs.WalkDirFunc) error,
	shouldSkipDir func(string, string) (bool, error),
) error {
	var testFiles []string

	err := walkDirFn(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			shouldSkip, skipErr := shouldSkipDir(rootDir, path)
			if skipErr != nil {
				return fmt.Errorf("inspect repository scan boundary: %w", skipErr)
			}

			if shouldSkip {
				return filepath.SkipDir
			}

			return nil
		}

		if strings.HasSuffix(path, "_test.go") {
			testFiles = append(testFiles, path)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("walking test files: %w", err)
	}

	return CheckFiles(logger, testFiles)
}
