// Copyright (c) 2025-2026 Justin Cranford.
// Package copyloopvar provides loop variable copy removal for Go 1.22+ code.
package copyloopvar

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	minGoVersion = "1.22" // Go 1.22+ has automatic loop variable scoping.
)

// fixCopyLoopVar removes unnecessary loop variable copies in Go 1.22+ code.
// Returns the number of files processed, modified, and issues fixed.
func Fix(logger *cryptoutilCmdCicdCommon.Logger, rootDir string, goVersion string) (int, int, int, error) {
	return fixWithScan(logger, rootDir, goVersion, cryptoutilCmdCicdCommon.ShouldSkipRepositoryScanDir)
}

func fixWithScan(
	logger *cryptoutilCmdCicdCommon.Logger,
	rootDir string,
	goVersion string,
	shouldSkipDir func(string, string) (bool, error),
) (int, int, int, error) {
	// Check Go version.
	if !IsGoVersionSupported(goVersion) {
		logger.Log(fmt.Sprintf("Skipping: Go version %s < %s (automatic loop variable scoping)", goVersion, minGoVersion))

		return 0, 0, 0, nil
	}

	logger.Log(fmt.Sprintf("Analyzing Go %s code for unnecessary loop variable copies", goVersion))

	var processed, modified, issuesFixed int

	if err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			shouldSkip, skipErr := shouldSkipDir(rootDir, path)
			if skipErr != nil {
				return fmt.Errorf("inspect repository scan boundary %s: %w", path, skipErr)
			}

			if shouldSkip {
				return filepath.SkipDir
			}

			relativePath, relErr := filepath.Rel(rootDir, path)
			if relErr != nil {
				return fmt.Errorf("failed to determine relative path for %s: %w", path, relErr)
			}

			relativePath = filepath.ToSlash(relativePath)
			for _, excludedDir := range cryptoutilSharedMagic.DirectoryNameExclusions {
				if relativePath == excludedDir {
					return filepath.SkipDir
				}
			}

			return nil
		}

		// Skip directories, non-Go files, test files, and generated files.
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			strings.HasSuffix(path, "_gen.go") || strings.Contains(path, "openapi_gen_") {
			return nil
		}

		changed, fixes, fixErr := FixInFile(logger, path)
		if fixErr != nil {
			return fmt.Errorf("failed to process %s: %w", path, fixErr)
		}

		processed++

		if changed {
			modified++
			issuesFixed += fixes
			logger.Log(fmt.Sprintf("Removed %d unnecessary loop variable copies in: %s", fixes, path))
		}

		return nil
	}); err != nil {
		return processed, modified, issuesFixed, fmt.Errorf("failed to walk directory: %w", err)
	}

	return processed, modified, issuesFixed, nil
}

// fixCopyLoopVarInFile removes unnecessary loop variable copies from a single file.
func FixInFile(_ *cryptoutilCmdCicdCommon.Logger, filePath string) (bool, int, error) {
	createFile := func(path string) (io.WriteCloser, error) {
		return os.Create(path)
	}

	return fixInFile(filePath, createFile, printer.Fprint)
}

func fixInFile(
	filePath string,
	createFile func(string) (io.WriteCloser, error),
	printNode func(io.Writer, *token.FileSet, any) error,
) (bool, int, error) {
	fset := token.NewFileSet()

	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return false, 0, fmt.Errorf("failed to parse file: %w", err)
	}

	fixCount := 0

	ast.Inspect(node, func(n ast.Node) bool {
		rangeStmt, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}

		// Check if the range statement body contains the loop variable copy pattern.
		body := rangeStmt.Body
		if body == nil || len(body.List) == 0 {
			return true
		}

		// Check if the first statement is a loop variable copy.
		assign, ok := body.List[0].(*ast.AssignStmt)
		if !ok {
			return true
		}

		if IsLoopVarCopy(rangeStmt, assign) {
			// Remove the assignment statement.
			body.List = body.List[1:]
			fixCount++
		}

		return true
	})

	if fixCount > 0 {
		// Write the modified AST back to the file.
		file, err := createFile(filePath)
		if err != nil {
			return false, fixCount, fmt.Errorf("failed to create file: %w", err)
		}
		defer file.Close() //nolint:errcheck // Defer close is best-effort.

		if err := printNode(file, fset, node); err != nil {
			return false, fixCount, fmt.Errorf("failed to write file: %w", err)
		}

		return true, fixCount, nil
	}

	return false, 0, nil
}

// isLoopVarCopy checks if an assignment is a loop variable copy (e.g., `x := x`).
func IsLoopVarCopy(rangeStmt *ast.RangeStmt, assign *ast.AssignStmt) bool {
	// Check for short variable declaration with :=
	if assign.Tok != token.DEFINE {
		return false
	}

	// Must have exactly one LHS and one RHS.
	if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}

	lhs, ok1 := assign.Lhs[0].(*ast.Ident)

	rhs, ok2 := assign.Rhs[0].(*ast.Ident)
	if !ok1 || !ok2 {
		return false
	}

	// Check if LHS and RHS are the same identifier.
	if lhs.Name != rhs.Name {
		return false
	}

	// Verify that the RHS identifier is the range loop variable.
	if rangeStmt.Value != nil {
		if valueIdent, ok := rangeStmt.Value.(*ast.Ident); ok {
			if valueIdent.Name == rhs.Name {
				return true
			}
		}
	}

	if rangeStmt.Key != nil {
		if keyIdent, ok := rangeStmt.Key.(*ast.Ident); ok {
			if keyIdent.Name == rhs.Name {
				return true
			}
		}
	}

	return false
}

// isGoVersionSupported checks if the Go version supports automatic loop variable scoping.
func IsGoVersionSupported(version string) bool {
	// Extract version number from string like "go1.26.1".
	version = strings.TrimPrefix(version, "go")

	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return false
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}

	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}

	// Minimum version is 1.22.
	return major > 1 || (major == 1 && minor >= 22)
}
