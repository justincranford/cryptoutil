// Copyright (c) 2025-2026 Justin Cranford.
// Package no_unaliased_cryptoutil_imports verifies that all cryptoutil imports use aliases.
package no_unaliased_cryptoutil_imports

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
	importBlockEndMarker = ")" // End of import block marker.
)

// Check validates all cryptoutil imports use aliases from .golangci.yml.
// Returns error if any unaliased cryptoutil imports are found.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return CheckInDir(logger, ".")
}

// CheckInDir validates all cryptoutil imports under rootDir.
func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	logger.Log("Checking for unaliased cryptoutil imports")

	violations, err := FindUnaliasedCryptoutilImportsInDir(rootDir, filepath.Walk)
	if err != nil {
		return fmt.Errorf("failed to check cryptoutil imports: %w", err)
	}

	if len(violations) > 0 {
		if err := PrintCryptoutilImportViolations(violations); err != nil {
			return fmt.Errorf("failed to print cryptoutil import violations: %w", err)
		}

		return fmt.Errorf("found %d unaliased cryptoutil imports", len(violations))
	}

	logger.Log("✅ All cryptoutil imports use aliases")

	return nil
}

func FindUnaliasedCryptoutilImports(walkFn func(string, filepath.WalkFunc) error) ([]string, error) {
	return FindUnaliasedCryptoutilImportsInDir(".", walkFn)
}

// FindUnaliasedCryptoutilImportsInDir scans Go files under rootDir with walkFn.
func FindUnaliasedCryptoutilImportsInDir(rootDir string, walkFn func(string, filepath.WalkFunc) error) ([]string, error) {
	var violations []string

	err := walkFn(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() && cryptoutilCmdCicdCommon.IsRepositoryScanExcludedDir(info.Name()) {
			return filepath.SkipDir
		}

		// Only check .go files (skip lint_fitness - contains embedded Go code as test data).
		normalizedPath := filepath.ToSlash(path)
		if !info.IsDir() && strings.HasSuffix(path, ".go") && !strings.Contains(normalizedPath, "lint_fitness/") {
			fileViolations, err := CheckGoFileForUnaliasedCryptoutilImports(path)
			if err != nil {
				return fmt.Errorf("error checking %s: %w", path, err)
			}

			violations = append(violations, fileViolations...)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("error walking directory tree: %w", err)
	}

	return violations, nil
}

func CheckGoFileForUnaliasedCryptoutilImports(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", path, err)
	}

	defer func() { _ = file.Close() }()

	var violations []string

	scanner := bufio.NewScanner(file)
	lineNum := 0
	inImportBlock := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Track import block.
		if trimmed == "import (" {
			inImportBlock = true

			continue
		}

		if trimmed == importBlockEndMarker && inImportBlock {
			inImportBlock = false

			continue
		}

		// Check for unaliased cryptoutil imports.
		// Pattern: starts with optional whitespace, then "cryptoutil/".
		// If it has an alias, it would be: alias "cryptoutil/..."
		// If it doesn't have an alias, it would be: "cryptoutil/..."
		if inImportBlock || strings.HasPrefix(trimmed, "import ") {
			// Extract the import line.
			importLine := trimmed

			if strings.HasPrefix(trimmed, "import ") {
				importLine = strings.TrimPrefix(trimmed, "import ")
			}

			importLine = strings.TrimSpace(importLine)

			// Check if it starts with "cryptoutil/" (unaliased).
			if strings.HasPrefix(importLine, `"cryptoutil/`) {
				violations = append(violations, fmt.Sprintf("%s:%d: unaliased cryptoutil import detected (must use importas alias)", path, lineNum))
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading %s: %w", path, err)
	}

	return violations, nil
}

func PrintCryptoutilImportViolations(violations []string) error {
	return printCryptoutilImportViolations(os.Stderr, violations)
}

func printCryptoutilImportViolations(output io.Writer, violations []string) error {
	lines := make([]string, 0, 2+len(violations)+5)
	lines = append(lines, "❌ Unaliased cryptoutil imports found:", "")

	for _, v := range violations {
		lines = append(lines, "  - "+v)
	}

	lines = append(lines,
		"",
		"Fix:",
		"  1. All cryptoutil imports MUST use aliases defined in .golangci.yml",
		"  2. Run: golangci-lint run --fix",
		"  3. If alias is missing, add it to .golangci.yml importas section",
	)

	if _, err := io.WriteString(output, strings.Join(lines, "\n")+"\n"); err != nil {
		return fmt.Errorf("failed to write cryptoutil import violations: %w", err)
	}

	return nil
}
