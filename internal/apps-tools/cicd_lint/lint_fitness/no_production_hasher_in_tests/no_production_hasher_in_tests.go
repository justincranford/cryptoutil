// Copyright (c) 2025-2026 Justin Cranford.
package no_production_hasher_in_tests

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

const (
	name                             = "no-production-hasher-in-tests"
	requiredDirectory                = "internal/apps"
	hashPasswordField                = "hashPasswordFn"
	verifyPasswordField              = "verifyPasswordFn"
	hashPasswordMethod               = "HashPassword"
	verifyPasswordMethod             = "VerifyPassword"
	testPasswordAuthenticatorFactory = "newTestUsernamePasswordAuthenticator"
)

func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
	rootDir, err := lintFitnessRegressionSupport.FindProjectRoot(os.Getwd)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return CheckInDir(logger, rootDir)
}

func CheckInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	fsys := os.DirFS(rootDir)
	if err := lintFitnessRegressionSupport.RequireDir(fsys, requiredDirectory); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	seamCache := make(map[string]bool)

	violations, err := lintFitnessRegressionSupport.ScanTestFiles(fsys, func(filePath string) bool {
		return lintFitnessRegressionSupport.IsUnder(filePath, requiredDirectory)
	}, func(file lintFitnessRegressionSupport.TestFile) []lintFitnessRegressionSupport.Violation {
		packageDir := path.Dir(file.Path)

		hasCalls := containsHasherCall(file.File)
		if !hasCalls {
			return nil
		}

		hasSeam, cached := seamCache[packageDir]
		if !cached {
			var seamErr error

			hasSeam, seamErr = packageHasHasherSeam(fsys, packageDir)
			if seamErr != nil {
				return []lintFitnessRegressionSupport.Violation{{Path: file.Path, Message: fmt.Sprintf("inspect hasher seam in %s: %v", packageDir, seamErr)}}
			}

			seamCache[packageDir] = hasSeam
		}

		if !hasSeam {
			return nil
		}

		return checkFile(file)
	})
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if err := lintFitnessRegressionSupport.Report(logger, name, violations); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

func containsHasherCall(file *ast.File) bool {
	found := false

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok && isHasherCall(call) {
			found = true
		}

		return true
	})

	return found
}

func checkFile(file lintFitnessRegressionSupport.TestFile) []lintFitnessRegressionSupport.Violation {
	var violations []lintFitnessRegressionSupport.Violation

	for _, declaration := range file.File.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil || !strings.HasPrefix(function.Name.Name, "Test") || isProductionWiringTest(function.Name.Name, file.Path) {
			continue
		}

		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || !isHasherCall(call) || hasTestHasherInjection(function.Body, hasherFunctionName(call)) {
				return true
			}

			position := file.Fset.Position(call.Pos())
			violations = append(violations, lintFitnessRegressionSupport.Violation{
				Path:    file.Path,
				Message: fmt.Sprintf("line %d: production %s call bypasses the test hasher seam", position.Line, hasherFunctionName(call)),
			})

			return true
		})
	}

	return violations
}

func packageHasHasherSeam(fsys fs.FS, packageDir string) (bool, error) {
	entries, err := fs.ReadDir(fsys, packageDir)
	if err != nil {
		return false, fmt.Errorf("read package directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		filePath := path.Join(packageDir, entry.Name())

		source, readErr := fs.ReadFile(fsys, filePath)
		if readErr != nil {
			return false, fmt.Errorf("read %s: %w", filePath, readErr)
		}

		file, parseErr := parser.ParseFile(token.NewFileSet(), filePath, source, 0)
		if parseErr != nil {
			return false, fmt.Errorf("parse %s: %w", filePath, parseErr)
		}

		hasSeam := false

		ast.Inspect(file, func(node ast.Node) bool {
			field, ok := node.(*ast.Field)
			if !ok {
				return true
			}

			for _, identifier := range field.Names {
				if identifier.Name == hashPasswordField || identifier.Name == verifyPasswordField {
					hasSeam = true
				}
			}

			return true
		})

		if hasSeam {
			return true, nil
		}
	}

	return false, nil
}

func isHasherCall(call *ast.CallExpr) bool {
	name := hasherFunctionName(call)

	return name == hashPasswordMethod || name == verifyPasswordMethod
}

func hasherFunctionName(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		return function.Name
	case *ast.SelectorExpr:
		return function.Sel.Name
	default:
		return ""
	}
}

func isProductionWiringTest(testName, filePath string) bool {
	lowerName := strings.ToLower(testName)

	return strings.Contains(lowerName, "production") ||
		strings.Contains(lowerName, "wiring") ||
		strings.HasSuffix(filePath, "_wiring_test.go")
}

func hasTestHasherInjection(functionBody *ast.BlockStmt, functionName string) bool {
	fieldName := "hashPasswordFn"
	if functionName == verifyPasswordMethod {
		fieldName = verifyPasswordField
	}

	injected := false

	ast.Inspect(functionBody, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && hasherFunctionName(call) == testPasswordAuthenticatorFactory {
			injected = true
		}

		assignment, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}

		for _, left := range assignment.Lhs {
			selector, isSelector := left.(*ast.SelectorExpr)
			if !isSelector || selector.Sel.Name != fieldName {
				continue
			}

			for _, right := range assignment.Rhs {
				switch value := right.(type) {
				case *ast.Ident:
					lowerName := strings.ToLower(value.Name)
					injected = injected || strings.Contains(lowerName, "fast") || strings.Contains(lowerName, "test") || strings.Contains(lowerName, "mock")
				case *ast.FuncLit:
					injected = true
				}
			}
		}

		return true
	})

	return injected
}
