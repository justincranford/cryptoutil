// Copyright (c) 2025-2026 Justin Cranford.
package single_linter_integration_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strconv"
	"strings"

	lintFitnessRegressionSupport "cryptoutil/internal/apps-tools/cicd_lint/common/regression_support"
)

type functionDefinition struct {
	file *ast.File
	decl *ast.FuncDecl
}

type workspaceAnalysis struct {
	packageDir string
	functions  map[string][]functionDefinition
}

func findIntegrationTests(fsys fs.FS, packageDir string, files []lintFitnessRegressionSupport.TestFile) ([]integrationTest, error) {
	analysis := workspaceAnalysis{packageDir: packageDir, functions: make(map[string][]functionDefinition)}
	for _, file := range files {
		analysis.addFile(file.File)
	}

	entries, err := fs.ReadDir(fsys, packageDir)
	if err != nil {
		return nil, fmt.Errorf("read package files: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		filePath := path.Join(packageDir, entry.Name())

		source, readErr := fs.ReadFile(fsys, filePath)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", filePath, readErr)
		}

		file, parseErr := parser.ParseFile(token.NewFileSet(), filePath, source, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", filePath, parseErr)
		}

		analysis.addFile(file)
	}

	var tests []integrationTest

	for _, file := range files {
		for _, decl := range file.File.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Body == nil || !strings.HasPrefix(function.Name.Name, "Test") {
				continue
			}

			definition := functionDefinition{file: file.File, decl: function}
			if analysis.scansWorkspace(definition, nil, make(map[*ast.FuncDecl]bool)) {
				tests = append(tests, integrationTest{filePath: file.Path, line: file.Fset.Position(function.Pos()).Line})
			}
		}
	}

	return tests, nil
}

func (analysis *workspaceAnalysis) addFile(file *ast.File) {
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Body == nil {
			continue
		}

		key := file.Name.Name + "." + function.Name.Name
		analysis.functions[key] = append(analysis.functions[key], functionDefinition{file: file, decl: function})
	}
}

func (analysis *workspaceAnalysis) scansWorkspace(definition functionDefinition, rootParameters map[string]bool, active map[*ast.FuncDecl]bool) bool {
	if active[definition.decl] {
		return false
	}

	active[definition.decl] = true
	defer delete(active, definition.decl)

	rootVars := make(map[string]bool)
	for name := range rootParameters {
		rootVars[name] = true
	}

	found := false

	ast.Inspect(definition.decl.Body, func(node ast.Node) bool {
		if found {
			return false
		}

		if assignment, ok := node.(*ast.AssignStmt); ok {
			for index, expression := range assignment.Rhs {
				if index >= len(assignment.Lhs) {
					break
				}

				if identifier, ok := assignment.Lhs[index].(*ast.Ident); ok {
					rootVars[identifier.Name] = isWorkspaceRoot(expression, rootVars)
				}
			}
		}

		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		key, name := analysis.callTarget(definition.file, call.Fun)
		if key == "" {
			return true
		}

		if name == "CheckInDir" || name == "checkInDir" {
			for _, argument := range call.Args {
				if isWorkspaceRoot(argument, rootVars) {
					found = true

					return false
				}
			}
		}

		for _, target := range analysis.functions[key] {
			parameters := rootArguments(target.decl, call.Args, rootVars)
			if analysis.scansWorkspace(target, parameters, active) {
				found = true

				return false
			}
		}

		return true
	})

	return found
}

func (analysis *workspaceAnalysis) callTarget(file *ast.File, expression ast.Expr) (string, string) {
	switch function := expression.(type) {
	case *ast.Ident:
		return file.Name.Name + "." + function.Name, function.Name
	case *ast.SelectorExpr:
		qualifier, ok := function.X.(*ast.Ident)
		if !ok {
			return "", ""
		}

		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil || importPath != "cryptoutil/"+analysis.packageDir {
				continue
			}

			importName := path.Base(importPath)
			if spec.Name != nil {
				importName = spec.Name.Name
			}

			if qualifier.Name == importName {
				return path.Base(analysis.packageDir) + "." + function.Sel.Name, function.Sel.Name
			}
		}
	}

	return "", ""
}

func rootArguments(function *ast.FuncDecl, arguments []ast.Expr, rootVars map[string]bool) map[string]bool {
	result := make(map[string]bool)
	index := 0

	for _, field := range function.Type.Params.List {
		for _, name := range field.Names {
			if index < len(arguments) && isWorkspaceRoot(arguments[index], rootVars) {
				result[name.Name] = true
			}

			index++
		}
	}

	return result
}

func isWorkspaceRoot(expression ast.Expr, rootVars map[string]bool) bool {
	switch value := expression.(type) {
	case *ast.Ident:
		return rootVars[value.Name]
	case *ast.CallExpr:
		switch function := value.Fun.(type) {
		case *ast.Ident:
			return strings.EqualFold(function.Name, "findProjectRoot")
		case *ast.SelectorExpr:
			return strings.EqualFold(function.Sel.Name, "findProjectRoot")
		}
	}

	return false
}
