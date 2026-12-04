// Copyright (c) 2025-2026 Justin Cranford.
package no_cicd_test_chdir

import (
	"fmt"
	"go/ast"
	"os"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

const (
	name              = "no-cicd-test-chdir"
	requiredDirectory = "internal/apps-tools/cicd_lint"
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
	osAlias := lintFitnessRegressionSupport.ImportedPackageName(file.File, "os")
	if osAlias == "" {
		return nil
	}

	var violations []lintFitnessRegressionSupport.Violation

	ast.Inspect(file.File, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || !lintFitnessRegressionSupport.IsSelectorCall(call, osAlias, "Chdir") {
			return true
		}

		position := file.Fset.Position(call.Pos())
		violations = append(violations, lintFitnessRegressionSupport.Violation{
			Path:    file.Path,
			Message: fmt.Sprintf("line %d: os.Chdir is forbidden in CICD tests", position.Line),
		})

		return true
	})

	return violations
}
