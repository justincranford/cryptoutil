// Copyright (c) 2025-2026 Justin Cranford.
// Package lint_gotest_test_sleep enforces that test files do not use time.Sleep.
// Per ENG-HANDBOOK.md §10.2, time.Sleep in tests indicates a poorly designed test
// that relies on timing rather than proper synchronization primitives (channels,
// sync.WaitGroup, context cancellation, or signal injection). Use channels and
// context-based coordination to make tests deterministic and fast.
//
// One certificate server utility test retains an error-path backoff in its listener loop.
package lint_gotest_test_sleep

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintGoTestCommon "cryptoutil/internal/apps-tools/cicd_lint/lint_gotest/common"
)

// testSleepPattern is the string to detect in test files.
const testSleepPattern = "time.Sleep("

// isExemptedFile allows only the certificate listener test that exercises error-path backoff.
func isExemptedFile(filePath string) bool {
	filePath = filepath.ToSlash(filePath)

	const allowedFile = "internal/shared/crypto/certificate/certificates_server_util_test.go"

	return filePath == allowedFile || strings.HasSuffix(filePath, "/"+allowedFile)
}

// Check scans test files for time.Sleep usage.
// Returns an error if any non-exempted violations are found.
func Check(logger *cryptoutilCmdCicdCommon.Logger, testFiles []string) error {
	logger.Log("Checking for time.Sleep usage in test files...")

	filteredFiles := lintGoTestCommon.FilterExcludedTestFiles(testFiles)

	if len(filteredFiles) == 0 {
		logger.Log("Test sleep check completed (no test files)")

		return nil
	}

	logger.Log(fmt.Sprintf("Found %d test files to check for time.Sleep usage", len(filteredFiles)))

	totalIssues := 0

	for _, filePath := range filteredFiles {
		if isExemptedFile(filePath) {
			continue
		}

		issues := checkTestSleep(filePath)

		if len(issues) > 0 {
			fmt.Fprintf(os.Stderr, "%s:\n", filePath)

			for _, issue := range issues {
				fmt.Fprintf(os.Stderr, "  - %s\n", issue)
			}

			totalIssues += len(issues)
		}
	}

	if totalIssues > 0 {
		logger.Log(fmt.Sprintf("Found %d time.Sleep violations", totalIssues))
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "Fix: Replace time.Sleep with proper synchronization primitives.")
		fmt.Fprintln(os.Stderr, "  - Use channels: <-doneCh or select { case <-doneCh: case <-ctx.Done(): }")
		fmt.Fprintln(os.Stderr, "  - Use sync.WaitGroup: wg.Wait()")
		fmt.Fprintln(os.Stderr, "  - Inject timing functions and advance a fake clock in tests")

		return fmt.Errorf("found %d time.Sleep violations", totalIssues)
	}

	logger.LogWithPrefix("test-sleep", "✅ No non-exempted time.Sleep usage found in test files")

	logger.Log("Test sleep check completed")

	return nil
}

// CheckTestSleepUsage checks a test file for time.Sleep usage.
func CheckTestSleepUsage(filePath string) []string {
	return checkTestSleep(filePath)
}

// checkTestSleep returns violation messages for each time.Sleep call found.
func checkTestSleep(filePath string) []string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return []string{fmt.Sprintf("Error reading file: %v", err)}
	}

	var issues []string

	lines := strings.Split(string(content), "\n")

	for i, line := range lines {
		if strings.Contains(line, testSleepPattern) {
			issues = append(issues, fmt.Sprintf("line %d: time.Sleep in test: %s", i+1, strings.TrimSpace(line)))
		}
	}

	return issues
}
