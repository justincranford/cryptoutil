// Copyright (c) 2025-2026 Justin Cranford.
package no_expensive_rsa_test_keys

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"strconv"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

const (
	name              = "no-expensive-rsa-test-keys"
	requiredDirectory = "internal"
	keygenDirectory   = "internal/shared/crypto/keygen"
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
		return lintFitnessRegressionSupport.IsUnder(filePath, requiredDirectory) &&
			!lintFitnessRegressionSupport.IsUnder(filePath, keygenDirectory) &&
			!strings.HasSuffix(filePath, "_bench_test.go")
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

		hasHighKeySize := lintFitnessRegressionSupport.HasHighRSAKeySize(function.Body)
		hasProbabilityGate := lintFitnessRegressionSupport.HasProbabilityGate(function.Body)
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}

			keySize, isRSAKeyGeneration := lintFitnessRegressionSupport.RSAKeySizeArgument(call, file.File)
			if !isRSAKeyGeneration {
				return true
			}

			if !lintFitnessRegressionSupport.IsHighRSAKeySize(keySize) &&
				(!hasHighKeySize || hasExplicitLowKeySize(keySize)) {
				return true
			}

			if hasProbabilityGate {
				return true
			}

			position := file.Fset.Position(call.Pos())
			violations = append(violations, lintFitnessRegressionSupport.Violation{
				Path:    file.Path,
				Message: fmt.Sprintf("line %d: RSA keys of 3072 bits or larger require TestProbQuarter/TestProbTenth gating", position.Line),
			})

			return true
		})
	}

	return violations
}

func hasExplicitLowKeySize(expression ast.Expr) bool {
	low := false

	ast.Inspect(expression, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.BasicLit:
			if value.Kind != token.INT {
				return true
			}

			bits, err := strconv.Atoi(value.Value)
			low = low || err == nil && bits < 3072
		case *ast.Ident:
			name := strings.ToLower(value.Name)
			low = low || strings.Contains(name, "rsa") && strings.Contains(name, "2048")
		}

		return true
	})

	return low
}
