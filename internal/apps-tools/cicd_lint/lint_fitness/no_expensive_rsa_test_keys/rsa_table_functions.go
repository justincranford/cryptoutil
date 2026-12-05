// Copyright (c) 2025-2026 Justin Cranford.
package no_expensive_rsa_test_keys

import (
	"go/ast"

	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

func tableFunctionGenerationIsGated(file *ast.File, body *ast.BlockStmt, target *ast.CallExpr) bool {
	var stack []ast.Node

	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]

			return true
		}

		stack = append(stack, node)
		if node != target {
			return true
		}

		var function *ast.FuncLit

		var row *ast.CompositeLit

		for i := len(stack) - 2; i >= 0; i-- {
			switch current := stack[i].(type) {
			case *ast.FuncLit:
				if function == nil {
					function = current
				}
			case *ast.CompositeLit:
				if function == nil {
					continue
				}

				if row == nil {
					row = current

					continue
				}

				array, ok := current.Type.(*ast.ArrayType)
				if !ok {
					return true
				}

				rowType, ok := array.Elt.(*ast.StructType)
				if !ok {
					return true
				}

				for _, field := range rowType.Fields.List {
					for _, identifier := range field.Names {
						value := tableRowField(row, rowType, identifier.Name)
						if value != nil && value.Pos() <= function.Pos() && value.End() >= function.End() {
							found = tableFunctionIsGated(file, body, current, identifier.Name)
						}
					}
				}

				return true
			}
		}

		return true
	})

	return found
}

func tableFunctionIsGated(file *ast.File, body *ast.BlockStmt, table *ast.CompositeLit, functionField string) bool {
	tableName := ""

	ast.Inspect(body, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || assign.Rhs[0] != table {
			return true
		}

		name, ok := assign.Lhs[0].(*ast.Ident)
		if ok {
			tableName = name.Name
		}

		return true
	})

	if tableName == "" {
		return false
	}

	found := false
	valid := true

	ast.Inspect(body, func(node ast.Node) bool {
		loop, ok := node.(*ast.RangeStmt)
		if !ok {
			return true
		}

		tableIdentifier, ok := loop.X.(*ast.Ident)
		if !ok || tableIdentifier.Name != tableName {
			return true
		}

		value, ok := loop.Value.(*ast.Ident)
		if !ok {
			return true
		}

		ast.Inspect(loop.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || !lintFitnessRegressionSupport.IsSelectorCall(call, value.Name, functionField) {
				return true
			}

			field := &ast.SelectorExpr{X: value, Sel: ast.NewIdent(functionField)}
			found = true
			valid = valid && hasEarlierProbabilityGate(file, body, call, field)

			return true
		})

		return true
	})

	return found && valid
}
