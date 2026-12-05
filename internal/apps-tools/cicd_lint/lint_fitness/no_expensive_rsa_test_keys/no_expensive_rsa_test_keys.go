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
	skipProbability   = "SkipByProbability"
	probQuarter       = "TestProbQuarter"
	probTenth         = "TestProbTenth"
	dotImportAlias    = "."
	blankImportAlias  = "_"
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
				for _, helperKeySize := range ungatedHelperRSAKeySizes(file.File, function.Body, call) {
					if hasEarlierProbabilityGate(file.File, function.Body, call, helperKeySize) {
						continue
					}

					position := file.Fset.Position(call.Pos())
					violations = append(violations, lintFitnessRegressionSupport.Violation{
						Path:    file.Path,
						Message: fmt.Sprintf("line %d: RSA keys of 3072 bits or larger require TestProbQuarter/TestProbTenth gating", position.Line),
					})

					break
				}

				return true
			}

			highKeySize := lintFitnessRegressionSupport.IsHighRSAKeySize(keySize)
			if !highKeySize && !hasExplicitLowKeySize(keySize) {
				tableHigh, isTable := hasHighTableKeySize(function.Body, call, keySize)
				if isTable {
					highKeySize = tableHigh
				} else {
					highKeySize = hasHighKeySize || hasAssignedKeySize(function.Body, call, keySize, lintFitnessRegressionSupport.IsHighRSAKeySize)
				}
			}

			if !highKeySize {
				return true
			}

			if hasProbabilityGate && (tableFunctionGenerationIsGated(file.File, function.Body, call) || hasEarlierProbabilityGate(file.File, function.Body, call, keySize)) {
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

func hasAssignedKeySize(body *ast.BlockStmt, target *ast.CallExpr, keySize ast.Expr, matches func(ast.Expr) bool) bool {
	identifier, ok := keySize.(*ast.Ident)
	if !ok {
		return false
	}

	high := false

	ast.Inspect(body, func(node ast.Node) bool {
		assignment, ok := node.(*ast.AssignStmt)
		if !ok || assignment.End() >= target.Pos() {
			return true
		}

		for index, left := range assignment.Lhs {
			assigned, ok := left.(*ast.Ident)
			if ok && assigned.Name == identifier.Name && (assigned.Obj == nil || identifier.Obj == nil || assigned.Obj == identifier.Obj) &&
				index < len(assignment.Rhs) && matches(assignment.Rhs[index]) {
				high = true
			}
		}

		return true
	})

	return high
}

func fixedProbabilityCoversKeySize(file *ast.File, body *ast.BlockStmt, target *ast.CallExpr, keySize, probability ast.Expr) bool {
	if !probabilityCoversKeySize(file, keySize, probability) {
		return false
	}

	if hasAssignedKeySize(body, target, keySize, func(value ast.Expr) bool {
		return !probabilityCoversKeySize(file, value, probability)
	}) {
		return false
	}

	field, ok := keySize.(*ast.SelectorExpr)
	if !ok {
		return true
	}

	table, rowType := tableForSelector(body, target, field)
	if table == nil {
		return true
	}

	for _, element := range table.Elts {
		row, ok := element.(*ast.CompositeLit)
		if !ok {
			return false
		}

		key := tableRowField(row, rowType, field.Sel.Name)
		if key != nil && lintFitnessRegressionSupport.IsHighRSAKeySize(key) && !probabilityCoversKeySize(file, key, probability) {
			return false
		}
	}

	return true
}

func probabilityCoversKeySize(file *ast.File, keySize, probability ast.Expr) bool {
	probabilityName := reducedProbabilityName(file, probability)
	if probabilityName == "" {
		return false
	}

	large := false

	ast.Inspect(keySize, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.BasicLit:
			if value.Kind == token.INT {
				bits, err := strconv.Atoi(value.Value)
				large = large || err == nil && bits >= 4096
			}
		case *ast.Ident:
			name := strings.ToLower(value.Name)
			large = large || strings.Contains(name, "rsa") && (strings.Contains(name, "4096") || strings.Contains(name, "8192"))
		}

		return true
	})

	if !large {
		return true
	}

	return probabilityName == probTenth
}

func reducedProbabilityName(file *ast.File, expression ast.Expr) string {
	alias := lintFitnessRegressionSupport.ImportedPackageName(file, "cryptoutil/internal/shared/magic")

	var name string

	switch value := expression.(type) {
	case *ast.Ident:
		if alias == dotImportAlias && value.Obj == nil {
			name = value.Name
		}
	case *ast.SelectorExpr:
		receiver, ok := value.X.(*ast.Ident)
		if ok && alias != "" && alias != blankImportAlias && receiver.Name == alias && receiver.Obj == nil {
			name = value.Sel.Name
		}
	}

	if name == probQuarter || name == probTenth {
		return name
	}

	return ""
}

func tableProbabilitiesAreReduced(file *ast.File, body *ast.BlockStmt, target *ast.CallExpr, keySize, probability ast.Expr) bool {
	keyField, ok := keySize.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	probabilityField, ok := probability.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	keyReceiver, ok := keyField.X.(*ast.Ident)
	if !ok {
		return false
	}

	probabilityReceiver, ok := probabilityField.X.(*ast.Ident)
	if !ok || keyReceiver.Name != probabilityReceiver.Name {
		return false
	}

	table, rowType := tableForSelector(body, target, keyField)
	if table == nil {
		return false
	}

	return tableRowsHaveReducedProbabilities(file, table, rowType, keyField.Sel.Name, probabilityField.Sel.Name)
}

func hasHighTableKeySize(body *ast.BlockStmt, target *ast.CallExpr, keySize ast.Expr) (bool, bool) {
	field, ok := keySize.(*ast.SelectorExpr)
	if !ok {
		return false, false
	}

	table, rowType := tableForSelector(body, target, field)
	if table == nil {
		return false, false
	}

	for _, element := range table.Elts {
		row, ok := element.(*ast.CompositeLit)
		if !ok {
			continue
		}

		key := tableRowField(row, rowType, field.Sel.Name)
		if key != nil && lintFitnessRegressionSupport.IsHighRSAKeySize(key) {
			return true, true
		}
	}

	return false, true
}

func tableForSelector(body *ast.BlockStmt, target *ast.CallExpr, field *ast.SelectorExpr) (*ast.CompositeLit, *ast.StructType) {
	receiver, ok := field.X.(*ast.Ident)
	if !ok {
		return nil, nil
	}

	var tableIdentifier *ast.Ident

	ast.Inspect(body, func(node ast.Node) bool {
		loop, ok := node.(*ast.RangeStmt)
		if !ok || target.Pos() < loop.Body.Pos() || target.End() > loop.Body.End() {
			return true
		}

		value, ok := loop.Value.(*ast.Ident)
		if !ok || value.Name != receiver.Name || receiver.Obj != nil && value.Obj != receiver.Obj {
			return true
		}

		table, ok := loop.X.(*ast.Ident)
		if ok {
			tableIdentifier = table
		}

		return true
	})

	if tableIdentifier == nil {
		return nil, nil
	}

	var result *ast.CompositeLit

	var resultType *ast.StructType

	ast.Inspect(body, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}

		identifier, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || identifier.Name != tableIdentifier.Name || tableIdentifier.Obj != nil && identifier.Obj != tableIdentifier.Obj {
			return true
		}

		table, ok := assign.Rhs[0].(*ast.CompositeLit)
		if !ok {
			return true
		}

		array, ok := table.Type.(*ast.ArrayType)
		if !ok {
			return true
		}

		rowType, ok := array.Elt.(*ast.StructType)
		if !ok {
			return true
		}

		result = table
		resultType = rowType

		return false
	})

	return result, resultType
}

func tableRowsHaveReducedProbabilities(file *ast.File, table *ast.CompositeLit, rowType *ast.StructType, keyName, probabilityName string) bool {
	highRows := 0

	for _, element := range table.Elts {
		row, ok := element.(*ast.CompositeLit)
		if !ok {
			return false
		}

		key := tableRowField(row, rowType, keyName)
		if key == nil || !lintFitnessRegressionSupport.IsHighRSAKeySize(key) {
			continue
		}

		highRows++

		if !probabilityCoversKeySize(file, key, tableRowField(row, rowType, probabilityName)) {
			return false
		}
	}

	return highRows > 0
}

func tableRowField(row *ast.CompositeLit, rowType *ast.StructType, name string) ast.Expr {
	for _, element := range row.Elts {
		if keyed, ok := element.(*ast.KeyValueExpr); ok {
			key, ok := keyed.Key.(*ast.Ident)
			if ok && key.Name == name {
				return keyed.Value
			}
		}
	}

	index := 0

	for _, field := range rowType.Fields.List {
		for _, identifier := range field.Names {
			if identifier.Name == name && index < len(row.Elts) {
				if _, keyed := row.Elts[index].(*ast.KeyValueExpr); !keyed {
					return row.Elts[index]
				}
			}

			index++
		}

		if len(field.Names) == 0 {
			index++
		}
	}

	return nil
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
