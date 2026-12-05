// Copyright (c) 2025-2026 Justin Cranford.
package single_linter_integration_test

import (
	"fmt"
	"os"
	"path"
	"sort"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	name              = "single-linter-integration-test"
	requiredDirectory = cryptoutilSharedMagic.CICDLintFitnessDir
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

	filesByPackage := make(map[string][]lintFitnessRegressionSupport.TestFile)

	violations, err := lintFitnessRegressionSupport.ScanTestFiles(fsys, func(filePath string) bool {
		return lintFitnessRegressionSupport.IsUnder(filePath, requiredDirectory)
	}, func(file lintFitnessRegressionSupport.TestFile) []lintFitnessRegressionSupport.Violation {
		packageDir := path.Dir(file.Path)
		filesByPackage[packageDir] = append(filesByPackage[packageDir], file)

		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	packageDirs := make([]string, 0, len(filesByPackage))
	for packageDir := range filesByPackage {
		packageDirs = append(packageDirs, packageDir)
	}

	sort.Strings(packageDirs)

	for _, packageDir := range packageDirs {
		integrationTests, inspectErr := findIntegrationTests(fsys, packageDir, filesByPackage[packageDir])
		if inspectErr != nil {
			violations = append(violations, lintFitnessRegressionSupport.Violation{Path: packageDir, Message: inspectErr.Error()})

			continue
		}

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
