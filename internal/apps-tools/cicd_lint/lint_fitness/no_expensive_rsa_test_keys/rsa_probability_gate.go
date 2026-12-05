// Copyright (c) 2025-2026 Justin Cranford.
package no_expensive_rsa_test_keys

import (
	"go/ast"

	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

func ungatedHelperRSAKeySizes(file *ast.File, body *ast.BlockStmt, call *ast.CallExpr) []ast.Expr {
	identifier, ok := call.Fun.(*ast.Ident)
	if !ok || identifier.Obj == nil {
		return nil
	}

	function, ok := identifier.Obj.Decl.(*ast.FuncDecl)
	if !ok || function.Body == nil {
		return nil
	}

	var sizes []ast.Expr

	ast.Inspect(function.Body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}

		generation, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		size, ok := lintFitnessRegressionSupport.RSAKeySizeArgument(generation, file)
		if !ok {
			return true
		}

		size = helperArgument(function, call, size)
		highSizes := helperHighRSAKeySizes(body, call, size)

		for _, highSize := range highSizes {
			if !helperReceivesCurrentTest(file, body, call, function) || !hasEarlierProbabilityGate(file, function.Body, generation, highSize) {
				sizes = append(sizes, size)

				break
			}
		}

		return true
	})

	return sizes
}

func helperHighRSAKeySizes(body *ast.BlockStmt, call *ast.CallExpr, size ast.Expr) []ast.Expr {
	if lintFitnessRegressionSupport.IsHighRSAKeySize(size) {
		return []ast.Expr{size}
	}

	field, ok := size.(*ast.SelectorExpr)
	if !ok {
		return nil
	}

	table, rowType := tableForSelector(body, call, field)
	if table == nil {
		return nil
	}

	var sizes []ast.Expr

	for _, element := range table.Elts {
		row, ok := element.(*ast.CompositeLit)
		if !ok {
			continue
		}

		rowSize := tableRowField(row, rowType, field.Sel.Name)
		if rowSize != nil && lintFitnessRegressionSupport.IsHighRSAKeySize(rowSize) {
			sizes = append(sizes, rowSize)
		}
	}

	return sizes
}

func helperArgument(helper *ast.FuncDecl, call *ast.CallExpr, size ast.Expr) ast.Expr {
	identifier, ok := size.(*ast.Ident)
	if !ok || identifier.Obj == nil {
		return size
	}

	index := 0

	for _, field := range helper.Type.Params.List {
		for _, name := range field.Names {
			if name.Obj == identifier.Obj && index < len(call.Args) {
				return call.Args[index]
			}

			index++
		}

		if len(field.Names) == 0 {
			index++
		}
	}

	return size
}

func helperReceivesCurrentTest(file *ast.File, body *ast.BlockStmt, call *ast.CallExpr, helper *ast.FuncDecl) bool {
	parameter := testParameterObject(helper.Type)
	if parameter == nil {
		return false
	}

	index := 0

	for _, field := range helper.Type.Params.List {
		for _, name := range field.Names {
			if name == parameter {
				if index >= len(call.Args) {
					return false
				}

				argument, ok := call.Args[index].(*ast.Ident)
				if !ok {
					return false
				}

				var stack []ast.Node

				matches := false

				ast.Inspect(body, func(node ast.Node) bool {
					if node == nil {
						stack = stack[:len(stack)-1]

						return true
					}

					stack = append(stack, node)
					if node == call {
						current := enclosingTestParameter(file, body, stack)
						matches = current != nil && current.Obj != nil && current.Obj == argument.Obj
					}

					return true
				})

				return matches
			}

			index++
		}

		if len(field.Names) == 0 {
			index++
		}
	}

	return false
}

func hasEarlierProbabilityGate(file *ast.File, body *ast.BlockStmt, target *ast.CallExpr, keySize ast.Expr) bool {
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

		for i, ancestor := range stack {
			var statements []ast.Stmt

			switch current := ancestor.(type) {
			case *ast.BlockStmt:
				statements = current.List
			case *ast.CaseClause:
				statements = current.Body
			default:
				continue
			}

			testParameter := enclosingTestParameter(file, body, stack[:i+1])

			for _, statement := range statements {
				if statement.End() >= target.Pos() {
					break
				}

				expression, ok := statement.(*ast.ExprStmt)
				if !ok {
					continue
				}

				gate, ok := expression.X.(*ast.CallExpr)
				if !ok || len(gate.Args) < 2 {
					continue
				}

				if isProbabilityGate(file, gate, testParameter) && (fixedProbabilityCoversKeySize(file, body, target, keySize, gate.Args[1]) ||
					tableProbabilitiesAreReduced(file, body, target, keySize, gate.Args[1])) {
					found = true
				}
			}
		}

		return true
	})

	return found
}

func enclosingTestParameter(file *ast.File, body *ast.BlockStmt, stack []ast.Node) *ast.Ident {
	for i := len(stack) - 1; i >= 0; i-- {
		if function, ok := stack[i].(*ast.FuncLit); ok {
			if parameter := testParameterObject(function.Type); parameter != nil {
				return parameter
			}
		}
	}

	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && function.Body == body {
			return testParameterObject(function.Type)
		}
	}

	return nil
}

func testParameterObject(function *ast.FuncType) *ast.Ident {
	if function.Params == nil {
		return nil
	}

	for _, field := range function.Params.List {
		pointer, ok := field.Type.(*ast.StarExpr)
		if !ok {
			continue
		}

		selector, ok := pointer.X.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "T" && len(field.Names) == 1 {
			return field.Names[0]
		}
	}

	return nil
}

func isProbabilityGate(file *ast.File, gate *ast.CallExpr, testParameter *ast.Ident) bool {
	argument, ok := gate.Args[0].(*ast.Ident)
	if !ok || testParameter == nil || testParameter.Obj == nil || argument.Obj != testParameter.Obj {
		return false
	}

	alias := lintFitnessRegressionSupport.ImportedPackageName(file, "cryptoutil/internal/shared/util/random")

	switch function := gate.Fun.(type) {
	case *ast.SelectorExpr:
		receiver, ok := function.X.(*ast.Ident)

		return ok && alias != "" && alias != blankImportAlias && receiver.Name == alias && receiver.Obj == nil && function.Sel.Name == skipProbability
	case *ast.Ident:
		return alias == dotImportAlias && function.Name == skipProbability && function.Obj == nil
	default:
		return false
	}
}
