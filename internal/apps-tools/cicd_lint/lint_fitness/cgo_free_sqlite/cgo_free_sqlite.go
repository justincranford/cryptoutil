// Copyright (c) 2025-2026 Justin Cranford.
// Package cgo_free_sqlite verifies that source code uses the CGO-free SQLite driver.
package cgo_free_sqlite

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedUtilFiles "cryptoutil/internal/shared/util/files"
)

const (
	bannedCGOModule          = "github.com/mattn/go-sqlite3"
	bannedCGOMigrateModule   = "github.com/golang-migrate/migrate/v4/database/sqlite3"
	requiredCGOModule        = "modernc.org/sqlite"
	requiredCGOMigrateModule = "github.com/golang-migrate/migrate/v4/database/sqlite"
)

// Check verifies the project uses CGO-free SQLite (modernc.org/sqlite).
// Returns error if banned CGO SQLite module found or required module missing.
func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	return CheckInDir(logger, ".")
}

// CheckInDir verifies CGO-free SQLite compliance under rootDir.
func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	logger.Log("Checking CGO-free SQLite compliance")

	// Check go.mod for banned CGO sqlite module (direct dependencies only).
	goModPath := filepath.Join(rootDir, "go.mod")

	goModViolations, err := CheckGoModForCGO(goModPath)
	if err != nil {
		return fmt.Errorf("failed to check go.mod: %w", err)
	}

	// Check *.go files for banned CGO sqlite import.
	importViolations, err := CheckGoFilesForCGOInDir(rootDir)
	if err != nil {
		return fmt.Errorf("failed to check Go files: %w", err)
	}

	// Check that required CGO-free module exists.
	hasRequired, err := CheckRequiredCGOModule(goModPath)
	if err != nil {
		return fmt.Errorf("failed to check required module: %w", err)
	}

	if len(goModViolations) > 0 || len(importViolations) > 0 || !hasRequired {
		if err := PrintCGOViolations(goModViolations, importViolations, hasRequired); err != nil {
			return fmt.Errorf("failed to print CGO validation failures: %w", err)
		}

		return fmt.Errorf("CGO validation failed")
	}

	logger.Log("✅ CGO-free validation passed")

	return nil
}

func CheckGoModForCGO(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open go.mod: %w", err)
	}

	defer func() { _ = file.Close() }()

	var violations []string

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		// Only flag DIRECT dependencies (lines without "// indirect").
		// Indirect dependencies are acceptable since we're not importing them.
		if strings.Contains(line, bannedCGOModule) && !strings.Contains(line, "// indirect") {
			violations = append(violations, fmt.Sprintf("go.mod:%d: banned CGO module '%s' (direct dependency)", lineNum, bannedCGOModule))
		}

		if strings.Contains(line, bannedCGOMigrateModule) && !strings.Contains(line, "// indirect") {
			violations = append(violations, fmt.Sprintf("go.mod:%d: banned CGO migrate module '%s' (direct dependency)", lineNum, bannedCGOMigrateModule))
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading go.mod: %w", err)
	}

	return violations, nil
}

func CheckRequiredCGOModule(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("failed to open go.mod: %w", err)
	}

	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.Contains(line, requiredCGOModule) {
			return true, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("error reading go.mod: %w", err)
	}

	return false, nil
}

func CheckGoFilesForCGO() ([]string, error) {
	return CheckGoFilesForCGOInDir(".")
}

// CheckGoFilesForCGOInDir scans Go source files under rootDir for banned CGO imports.
func CheckGoFilesForCGOInDir(rootDir string) ([]string, error) {
	return checkGoFilesForCGO(rootDir, cryptoutilSharedUtilFiles.ListAllFiles)
}

func checkGoFilesForCGO(rootDir string, listAllFilesFn func(string) (map[string][]string, error)) ([]string, error) {
	filesByExtension, err := listAllFilesFn(rootDir)
	if err != nil {
		return nil, fmt.Errorf("error listing project files: %w", err)
	}

	var violations []string

	for _, path := range filesByExtension["go"] {
		fileViolations, err := CheckGoFileForCGO(path)
		if err != nil {
			return nil, fmt.Errorf("error checking %s: %w", path, err)
		}

		violations = append(violations, fileViolations...)
	}

	return violations, nil
}

func CheckGoFileForCGO(path string) ([]string, error) {
	// Skip checking the linting package itself (would flag its own string literals).
	if strings.Contains(path, "lint_go") || strings.Contains(path, "lint_fitness") || strings.Contains(path, "check_no_cgo_sqlite") {
		return nil, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", path, err)
	}

	defer func() { _ = file.Close() }()

	var violations []string

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		// Check for actual import statements, not just string literals.
		if (strings.Contains(line, "import") || strings.HasPrefix(line, "_")) &&
			strings.Contains(line, `"github.com/mattn/go-sqlite3"`) {
			violations = append(violations, fmt.Sprintf("%s:%d: banned CGO import detected", path, lineNum))
		}

		if (strings.Contains(line, "import") || strings.HasPrefix(line, "_")) &&
			strings.Contains(line, `"github.com/golang-migrate/migrate/v4/database/sqlite3"`) {
			violations = append(violations, fmt.Sprintf("%s:%d: banned CGO migrate import detected", path, lineNum))
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading %s: %w", path, err)
	}

	return violations, nil
}

func PrintCGOViolations(goModViolations, importViolations []string, hasRequired bool) error {
	return printCGOViolations(os.Stderr, goModViolations, importViolations, hasRequired)
}

func printCGOViolations(output io.Writer, goModViolations, importViolations []string, hasRequired bool) error {
	lines := []string{"❌ CGO validation failed:", ""}

	if len(goModViolations) > 0 {
		lines = append(lines, "go.mod violations:")

		for _, v := range goModViolations {
			lines = append(lines, "  - "+v)
		}

		lines = append(lines, "")
	}

	if len(importViolations) > 0 {
		lines = append(lines, "Import violations:")

		for _, v := range importViolations {
			lines = append(lines, "  - "+v)
		}

		lines = append(lines, "")
	}

	if !hasRequired {
		lines = append(lines,
			"Required module missing:",
			"  - '"+requiredCGOModule+"' not found in go.mod",
			"  - Run: go get "+requiredCGOModule,
			"",
		)
	}

	lines = append(lines,
		"Fix:",
		"  1. Remove "+bannedCGOModule+" from go.mod and code",
		"  2. Remove "+bannedCGOMigrateModule+" from go.mod and code",
		"  3. Use "+requiredCGOModule+" (CGO-free) instead",
		"  4. Use "+requiredCGOMigrateModule+" (CGO-free) instead",
		"  5. Run: go mod tidy",
	)

	if _, err := io.WriteString(output, strings.Join(lines, "\n")+"\n"); err != nil {
		return fmt.Errorf("failed to write CGO validation output: %w", err)
	}

	return nil
}
