// Copyright (c) 2025-2026 Justin Cranford.
package single_linter_integration_test

import (
	"fmt"
	"go/ast"
	"os"
	"path"
	"sort"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	name              = "single-linter-integration-test"
	requiredDirectory = cryptoutilSharedMagic.CICDLintFitnessDir
	getwdSelectorName = "Getwd"
)

type integrationTest struct {
	filePath string
	line     int
}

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

	byPackage := make(map[string][]integrationTest)

	_, err := lintFitnessRegressionSupport.ScanTestFiles(fsys, func(filePath string) bool {
		return lintFitnessRegressionSupport.IsUnder(filePath, requiredDirectory)
	}, func(file lintFitnessRegressionSupport.TestFile) []lintFitnessRegressionSupport.Violation {
		byPackage = collectIntegrationTests(file, byPackage)

		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	var violations []lintFitnessRegressionSupport.Violation

	packageDirs := make([]string, 0, len(byPackage))
	for packageDir := range byPackage {
		packageDirs = append(packageDirs, packageDir)
	}

	sort.Strings(packageDirs)

	for _, packageDir := range packageDirs {
		integrationTests := byPackage[packageDir]
		if len(integrationTests) <= 1 {
			continue
		}

		for _, test := range integrationTests {
			violations = append(violations, lintFitnessRegressionSupport.Violation{
				Path:    test.filePath,
				Message: fmt.Sprintf("line %d: package %s has %d real-repository integration tests; keep at most one", test.line, packageDir, len(integrationTests)),
			})
		}
	}

	if err := lintFitnessRegressionSupport.Report(logger, name, violations); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

func collectIntegrationTests(file lintFitnessRegressionSupport.TestFile, byPackage map[string][]integrationTest) map[string][]integrationTest {
	for _, declaration := range file.File.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil || !strings.HasPrefix(function.Name.Name, "Test") {
			continue
		}

		hasCheck := false
		hasCheckInDir := false
		hasRootLookup := false
		hasGetwd := false

		ast.Inspect(function.Body, func(node ast.Node) bool {
			switch value := node.(type) {
			case *ast.CallExpr:
				switch functionName(value.Fun) {
				case "Check":
					hasCheck = true
				case "CheckInDir":
					hasCheckInDir = true
				case "FindProjectRoot":
					hasRootLookup = true
				case getwdSelectorName:
					hasGetwd = true
				}
			case *ast.SelectorExpr:
				hasGetwd = hasGetwd || value.Sel.Name == getwdSelectorName
			}

			return true
		})

		namedIntegration := strings.Contains(strings.ToLower(function.Name.Name), "integration") ||
			strings.Contains(strings.ToLower(function.Name.Name), "realworkspace")
		if !hasCheck && (!hasCheckInDir || (!hasGetwd && !hasRootLookup && !namedIntegration)) {
			continue
		}

		position := file.Fset.Position(function.Pos())
		packageDir := path.Dir(file.Path)
		byPackage[packageDir] = append(byPackage[packageDir], integrationTest{filePath: file.Path, line: position.Line})
	}

	return byPackage
}

func functionName(expression ast.Expr) string {
	switch function := expression.(type) {
	case *ast.Ident:
		return function.Name
	case *ast.SelectorExpr:
		return function.Sel.Name
	default:
		return ""
	}
}
