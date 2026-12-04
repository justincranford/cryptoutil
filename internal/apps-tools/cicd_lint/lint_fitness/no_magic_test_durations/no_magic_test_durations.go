// Copyright (c) 2025-2026 Justin Cranford.
package no_magic_test_durations

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

const (
	name                = "no-magic-test-durations"
	requiredDirectory   = "internal"
	timeUnitHour        = "hour"
	timeUnitMicrosecond = "microsecond"
	timeUnitMillisecond = "millisecond"
	timeUnitMinute      = "minute"
	timeUnitNanosecond  = "nanosecond"
	timeUnitSecond      = "second"
)

var timeUnitNames = map[string]string{
	"Hour":        timeUnitHour,
	"Microsecond": timeUnitMicrosecond,
	"Millisecond": timeUnitMillisecond,
	"Minute":      timeUnitMinute,
	"Nanosecond":  timeUnitNanosecond,
	"Second":      timeUnitSecond,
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
	timeAlias := lintFitnessRegressionSupport.ImportedPackageName(file.File, "time")
	if timeAlias == "" {
		return nil
	}

	contextAlias := lintFitnessRegressionSupport.ImportedPackageName(file.File, "context")

	var violations []lintFitnessRegressionSupport.Violation

	ast.Inspect(file.File, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		durationArgument, found := durationCallArgument(call, timeAlias, contextAlias)
		if !found {
			return true
		}

		ast.Inspect(durationArgument, func(expression ast.Node) bool {
			multiplication, ok := expression.(*ast.BinaryExpr)
			if !ok || multiplication.Op != token.MUL {
				return true
			}

			unit, factor, ok := durationUnitAndFactor(multiplication, timeAlias)
			if !ok || !isNonDurationFactor(factor, unit) {
				return true
			}

			position := file.Fset.Position(multiplication.Pos())
			violations = append(violations, lintFitnessRegressionSupport.Violation{
				Path:    file.Path,
				Message: fmt.Sprintf("line %d: non-duration value is multiplied into a test timeout; use a time.Duration constant", position.Line),
			})

			return true
		})

		return true
	})

	return violations
}

func durationCallArgument(call *ast.CallExpr, timeAlias, contextAlias string) (ast.Expr, bool) {
	if lintFitnessRegressionSupport.IsSelectorCall(call, timeAlias, "Sleep") ||
		lintFitnessRegressionSupport.IsSelectorCall(call, timeAlias, "After") {
		if len(call.Args) > 0 {
			return call.Args[0], true
		}
	}

	if lintFitnessRegressionSupport.IsSelectorCall(call, contextAlias, "WithTimeout") && len(call.Args) > 1 {
		return call.Args[1], true
	}

	return nil, false
}

func durationUnitAndFactor(expression *ast.BinaryExpr, timeAlias string) (string, ast.Expr, bool) {
	if unit, ok := durationUnit(expression.X, timeAlias); ok {
		return unit, expression.Y, true
	}

	if unit, ok := durationUnit(expression.Y, timeAlias); ok {
		return unit, expression.X, true
	}

	return "", nil, false
}

func durationUnit(expression ast.Expr, timeAlias string) (string, bool) {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}

	packageName, ok := selector.X.(*ast.Ident)
	if !ok || packageName.Name != timeAlias {
		return "", false
	}

	unit, ok := timeUnitNames[selector.Sel.Name]

	return unit, ok
}

func isNonDurationFactor(expression ast.Expr, unit string) bool {
	switch value := expression.(type) {
	case *ast.BasicLit:
		return false
	case *ast.Ident:
		return isNonDurationName(value.Name, unit)
	case *ast.SelectorExpr:
		return isNonDurationName(value.Sel.Name, unit)
	default:
		return true
	}
}

func isNonDurationName(name, unit string) bool {
	lowerName := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lowerName, "seconds") && unit != timeUnitSecond:
		return true
	case strings.HasSuffix(lowerName, "milliseconds") && unit != timeUnitMillisecond:
		return true
	case strings.HasSuffix(lowerName, "minutes") && unit != timeUnitMinute:
		return true
	case strings.HasSuffix(lowerName, "hours") && unit != timeUnitHour:
		return true
	case strings.HasSuffix(lowerName, "nanoseconds") && unit != timeUnitNanosecond:
		return true
	case strings.HasSuffix(lowerName, "microseconds") && unit != timeUnitMicrosecond:
		return true
	case strings.Contains(lowerName, "duration") || strings.Contains(lowerName, "timeout") ||
		strings.Contains(lowerName, "interval") || strings.Contains(lowerName, "delay"):
		return false
	default:
		return true
	}
}
