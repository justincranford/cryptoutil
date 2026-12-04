// Copyright (c) 2025-2026 Justin Cranford.
package rsa_test_keysize_constants

import (
	"fmt"
	"go/ast"
	"os"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

const (
	name              = "rsa-test-keysize-constants"
	requiredDirectory = "internal"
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

	violations, err := lintFitnessRegressionSupport.ScanTestFiles(fsys, func(filePath string) bool {
		return lintFitnessRegressionSupport.IsUnder(filePath, requiredDirectory)
	}, checkFile)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if err := lintFitnessRegressionSupport.Report(logger, name, violations); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

func checkFile(file lintFitnessRegressionSupport.TestFile) []lintFitnessRegressionSupport.Violation {
	var violations []lintFitnessRegressionSupport.Violation

	for _, declaration := range file.File.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil || !strings.HasPrefix(function.Name.Name, "Test") {
			continue
		}

		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}

			keySize, isRSAKeyGeneration := lintFitnessRegressionSupport.RSAKeySizeArgument(call, file.File)
			if !isRSAKeyGeneration || hasNamedRSAKeySize(function.Body, keySize) {
				return true
			}

			position := file.Fset.Position(call.Pos())
			violations = append(violations, lintFitnessRegressionSupport.Violation{
				Path:    file.Path,
				Message: fmt.Sprintf("line %d: RSA key-size argument must use an RSA*KeySize constant", position.Line),
			})

			return true
		})
	}

	return violations
}

func hasNamedRSAKeySize(functionBody *ast.BlockStmt, expression ast.Expr) bool {
	if lintFitnessRegressionSupport.HasNamedRSAKeySize(expression) {
		return true
	}

	selector, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector || (!strings.Contains(strings.ToLower(selector.Sel.Name), "keysize") &&
		!strings.Contains(strings.ToLower(selector.Sel.Name), "bits")) {
		return false
	}

	return lintFitnessRegressionSupport.HasNamedRSAKeySize(functionBody)
}
