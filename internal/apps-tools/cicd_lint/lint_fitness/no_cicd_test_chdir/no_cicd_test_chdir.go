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
	testingAlias := lintFitnessRegressionSupport.ImportedPackageName(file.File, "testing")

	var violations []lintFitnessRegressionSupport.Violation

	ast.Inspect(file.File, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		isOSChdir := lintFitnessRegressionSupport.IsImportedName(call.Fun, osAlias, "Chdir")
		if !isOSChdir && !isTestingChdir(call, testingAlias) {
			return true
		}

		position := file.Fset.Position(call.Pos())
		violations = append(violations, lintFitnessRegressionSupport.Violation{
			Path:    file.Path,
			Message: fmt.Sprintf("line %d: changing the working directory is forbidden in CICD tests", position.Line),
		})

		return true
	})

	return violations
}

func isTestingChdir(call *ast.CallExpr, testingAlias string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Chdir" || testingAlias == "" {
		return false
	}

	receiver, ok := selector.X.(*ast.Ident)
	if !ok || receiver.Obj == nil {
		return false
	}

	return isTestingReceiver(receiver, testingAlias, make(map[ast.Node]bool))
}

func isTestingReceiver(receiver *ast.Ident, testingAlias string, seen map[ast.Node]bool) bool {
	if receiver.Obj == nil {
		return false
	}

	declaration, ok := receiver.Obj.Decl.(ast.Node)
	if !ok || seen[declaration] {
		return false
	}

	seen[declaration] = true

	switch declaration := declaration.(type) {
	case *ast.Field:
		return isTestingType(declaration.Type, testingAlias)
	case *ast.AssignStmt:
		for i, lhs := range declaration.Lhs {
			identifier, ok := lhs.(*ast.Ident)
			if ok && identifier.Obj == receiver.Obj && i < len(declaration.Rhs) {
				original, ok := declaration.Rhs[i].(*ast.Ident)

				return ok && isTestingReceiver(original, testingAlias, seen)
			}
		}
	case *ast.ValueSpec:
		if declaration.Type != nil {
			return isTestingType(declaration.Type, testingAlias)
		}

		for i, identifier := range declaration.Names {
			if identifier.Obj == receiver.Obj && i < len(declaration.Values) {
				original, ok := declaration.Values[i].(*ast.Ident)

				return ok && isTestingReceiver(original, testingAlias, seen)
			}
		}
	}

	return false
}

func isTestingType(expression ast.Expr, testingAlias string) bool {
	if pointer, ok := expression.(*ast.StarExpr); ok {
		expression = pointer.X
	}

	for _, name := range []string{"T", "B", "F", "TB"} {
		if lintFitnessRegressionSupport.IsImportedName(expression, testingAlias, name) {
			return true
		}
	}

	return false
}
