// Copyright (c) 2025-2026 Justin Cranford.
// Package file_size_limits enforces ENG-HANDBOOK.md Section 11.2.6 file size limits.
// Soft limit: 300 lines (warning), Hard limit: 500 lines (error).
// Excludes: *_gen.go, *_test.go, internal/shared/magic/ (constants only).
package file_size_limits

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

const (
	// softLimit is the line count threshold for a warning.
	softLimit = 300
	// hardLimit is the line count threshold for an error (violations block CI).
	hardLimit = 500
)

// Violation records a file that exceeds a size threshold.
type Violation struct {
	File    string
	Lines   int
	IsError bool // true = hard limit exceeded, false = soft limit warning
}

// Check enforces file size limits from the workspace root.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return CheckInDir(logger, ".")
}

// CheckInDir enforces file size limits under rootDir.
func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	return checkInDir(logger, rootDir, filepath.Walk)
}

func checkInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string, walkFn func(string, filepath.WalkFunc) error) error {
	return checkInDirWithDependencies(
		logger,
		rootDir,
		walkFn,
		cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir,
		countLines,
		os.Stderr,
	)
}

func checkInDirWithDependencies(
	logger *cryptoutilCmdCicdCommon.Logger,
	rootDir string,
	walkFn func(string, filepath.WalkFunc) error,
	shouldSkipDir func(string, string) (bool, error),
	countLinesFn func(string) (int, error),
	reportWriter io.Writer,
) error {
	logger.Log("Checking file size limits...")

	projectRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return fmt.Errorf("failed to resolve root dir: %w", err)
	}

	var violations []Violation

	walkErr := walkFn(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			shouldSkip, skipErr := shouldSkipDir(projectRoot, path)
			if skipErr != nil {
				return fmt.Errorf("inspect repository scan boundary: %w", skipErr)
			}

			if shouldSkip || info.Name() == "api" {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		if shouldExclude(path) {
			return nil
		}

		lines, countErr := countLinesFn(path)
		if countErr != nil {
			return countErr
		}

		if lines > hardLimit {
			violations = append(violations, Violation{File: path, Lines: lines, IsError: true})
		} else if lines > softLimit {
			violations = append(violations, Violation{File: path, Lines: lines, IsError: false})
		}

		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("filesystem walk failed: %w", walkErr)
	}

	hasErrors, reportErr := reportViolations(violations, projectRoot, reportWriter)
	if reportErr != nil {
		return fmt.Errorf("report file size violations: %w", reportErr)
	}

	if hasErrors {
		errorCount := 0

		for _, v := range violations {
			if v.IsError {
				errorCount++
			}
		}

		return fmt.Errorf("found %d files exceeding hard limit (%d lines)", errorCount, hardLimit)
	}

	logger.Log("File size limits check passed")

	return nil
}

// shouldExclude returns true if the file should be excluded from size checks.
func shouldExclude(path string) bool {
	base := filepath.Base(path)

	// Exclude generated files (both _gen.go and .gen.go patterns).
	if strings.HasSuffix(base, "_gen.go") || strings.HasSuffix(base, ".gen.go") {
		return true
	}

	// Exclude test files.
	if strings.HasSuffix(base, "_test.go") {
		return true
	}

	// Exclude magic constants package (constants only, no executable logic).
	if strings.Contains(filepath.ToSlash(path), "internal/shared/magic/") {
		return true
	}

	return false
}

// countLines counts the number of lines in a file.
func countLines(filePath string) (int, error) {
	return countLinesWithOpen(filePath, func(path string) (io.ReadCloser, error) {
		return os.Open(path) //nolint:gosec // filePath from filepath.Walk, controlled
	})
}

func countLinesWithOpen(filePath string, openFn func(string) (io.ReadCloser, error)) (int, error) {
	f, err := openFn(filePath)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", filePath, err)
	}

	defer func() { _ = f.Close() }()

	count := 0
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		count++
	}

	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("scanning file %s: %w", filePath, err)
	}

	return count, nil
}

// reportViolations writes violation information and reports whether any hard limit was exceeded.
func reportViolations(violations []Violation, projectRoot string, output io.Writer) (bool, error) {
	hasErrors := false

	for _, v := range violations {
		rel, err := filepath.Rel(projectRoot, v.File)
		if err != nil {
			return hasErrors, fmt.Errorf("resolve relative path for %s: %w", v.File, err)
		}

		if v.IsError {
			hasErrors = true
			if _, err := fmt.Fprintf(output, "ERROR: %s (%d lines, %d hard max)\n", rel, v.Lines, hardLimit); err != nil {
				return hasErrors, fmt.Errorf("write hard-limit report: %w", err)
			}

			continue
		}

		if _, err := fmt.Fprintf(output, "WARN:  %s (%d lines, %d soft max)\n", rel, v.Lines, softLimit); err != nil {
			return hasErrors, fmt.Errorf("write soft-limit report: %w", err)
		}
	}

	return hasErrors, nil
}
