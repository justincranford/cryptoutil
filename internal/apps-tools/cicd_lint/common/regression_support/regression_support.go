// Copyright (c) 2025-2026 Justin Cranford.
package regression_support

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedRepositoryScan "cryptoutil/internal/shared/util/repositoryscan"
)

const (
	rsaGenerateMultiPrimeKeyName = "GenerateMultiPrimeKey"
	skipByProbabilityName        = "SkipByProbability"
	testProbQuarterName          = "TestProbQuarter"
	testProbTenthName            = "TestProbTenth"
	dotImportAlias               = "."
)

type TestFile struct {
	Path string
	File *ast.File
	Fset *token.FileSet
}

type Violation struct {
	Path    string
	Message string
}

func RequireDir(fsys fs.FS, directory string) error {
	info, err := fs.Stat(fsys, directory)
	if err != nil {
		return fmt.Errorf("required directory %s: %w", directory, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("required path %s is not a directory", directory)
	}

	return nil
}

func FindProjectRoot(getwdFn func() (string, error)) (string, error) {
	directory, err := getwdFn()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}

	for {
		info, statErr := os.Stat(filepath.Join(directory, "go.mod"))
		if statErr == nil && !info.IsDir() {
			return directory, nil
		}

		if statErr != nil && !os.IsNotExist(statErr) {
			return "", fmt.Errorf("inspect go.mod under %s: %w", directory, statErr)
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("go.mod not found from %s", directory)
		}

		directory = parent
	}
}

func ScanTestFiles(fsys fs.FS, include func(string) bool, inspect func(TestFile) []Violation) ([]Violation, error) {
	var violations []Violation

	if err := RequireDir(fsys, "."); err != nil {
		return nil, fmt.Errorf("inspect Go test root: %w", err)
	}

	err := fs.WalkDir(fsys, ".", func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk %s: %w", filePath, walkErr)
		}

		if entry.IsDir() {
			skip, skipErr := cryptoutilSharedRepositoryScan.ShouldSkipDirFS(fsys, ".", filePath, cryptoutilCmdCicdCommon.IsRepositoryScanExcludedDir)
			if skipErr != nil {
				return fmt.Errorf("inspect repository marker in %s: %w", filePath, skipErr)
			}

			if skip {
				return fs.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(filePath, "_test.go") || (include != nil && !include(filePath)) {
			return nil
		}

		source, readErr := fs.ReadFile(fsys, filePath)
		if readErr != nil {
			violations = append(violations, Violation{Path: filePath, Message: fmt.Sprintf("read Go test file: %v", readErr)})

			return nil
		}

		fset := token.NewFileSet()

		file, parseErr := parser.ParseFile(fset, filePath, source, parser.ParseComments)
		if parseErr != nil {
			violations = append(violations, Violation{Path: filePath, Message: fmt.Sprintf("parse Go test file: %v", parseErr)})

			return nil
		}

		violations = append(violations, inspect(TestFile{Path: filePath, File: file, Fset: fset})...)

		return nil
	})
	if err != nil {
		return violations, fmt.Errorf("walk Go test files: %w", err)
	}

	return violations, nil
}

func Report(logger *cryptoutilCmdCicdCommon.Logger, name string, violations []Violation) error {
	for _, violation := range violations {
		logger.LogError(fmt.Errorf("%s: %s: %s", name, violation.Path, violation.Message))
	}

	if len(violations) > 0 {
		return fmt.Errorf("%s found %d violation(s)", name, len(violations))
	}

	logger.Log(fmt.Sprintf("%s check passed", name))

	return nil
}

func ImportedPackageName(file *ast.File, importPath string) string {
	for _, spec := range file.Imports {
		if spec.Path.Value != `"`+importPath+`"` {
			continue
		}

		if spec.Name != nil {
			return spec.Name.Name
		}

		return path.Base(importPath)
	}

	return ""
}

func IsSelectorCall(call *ast.CallExpr, receiver, method string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != method {
		return false
	}

	identifier, ok := selector.X.(*ast.Ident)

	return ok && identifier.Name == receiver
}

// IsImportedName matches a package member without accepting shadowed identifiers.
func IsImportedName(expression ast.Expr, alias, name string) bool {
	if alias == "" || alias == "_" {
		return false
	}

	switch value := expression.(type) {
	case *ast.Ident:
		return alias == dotImportAlias && value.Name == name && value.Obj == nil
	case *ast.SelectorExpr:
		receiver, ok := value.X.(*ast.Ident)

		return ok && alias != dotImportAlias && receiver.Name == alias && receiver.Obj == nil && value.Sel.Name == name
	default:
		return false
	}
}

func RSAKeySizeArgument(call *ast.CallExpr, file *ast.File) (ast.Expr, bool) {
	if len(call.Args) == 0 {
		return nil, false
	}

	callName := ""

	switch function := call.Fun.(type) {
	case *ast.SelectorExpr:
		callName = function.Sel.Name
	case *ast.Ident:
		callName = function.Name
	}

	switch callName {
	case "GenerateRSAKeyPair", "generateRSAKeyPair":
		return call.Args[0], true
	case "GenerateKey", rsaGenerateMultiPrimeKeyName:
		rsaAlias := ImportedPackageName(file, "crypto/rsa")
		if !IsImportedName(call.Fun, rsaAlias, callName) {
			return nil, false
		}

		keySizeIndex := 1
		if callName == rsaGenerateMultiPrimeKeyName {
			keySizeIndex = 2
		}

		if len(call.Args) <= keySizeIndex {
			return nil, false
		}

		return call.Args[keySizeIndex], true
	default:
		return nil, false
	}
}

func HasNamedRSAKeySize(node ast.Node) bool {
	named := false

	ast.Inspect(node, func(node ast.Node) bool {
		identifier, ok := node.(*ast.Ident)
		if ok {
			name := strings.ToLower(identifier.Name)
			if strings.Contains(name, "rsa") && (strings.Contains(name, "keysize") || strings.Contains(name, "bits")) {
				named = true
			}
		}

		return true
	})

	return named
}

func IsHighRSAKeySize(expr ast.Expr) bool {
	high := false

	ast.Inspect(expr, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.BasicLit:
			if value.Kind != token.INT {
				return true
			}

			bits, err := strconv.Atoi(value.Value)
			if err == nil && bits >= 3072 {
				high = true
			}
		case *ast.Ident:
			name := strings.ToLower(value.Name)
			high = high || strings.Contains(name, "rsa") && (strings.Contains(name, "3072") || strings.Contains(name, "4096") || strings.Contains(name, "8192"))
		}

		return true
	})

	return high
}

func HasHighRSAKeySize(node ast.Node) bool {
	high := false

	ast.Inspect(node, func(node ast.Node) bool {
		identifier, ok := node.(*ast.Ident)
		if !ok {
			return true
		}

		name := strings.ToLower(identifier.Name)
		high = high || strings.Contains(name, "rsa") && (strings.Contains(name, "3072") || strings.Contains(name, "4096") || strings.Contains(name, "8192"))

		return true
	})

	return high
}

func HasProbabilityGate(node ast.Node) bool {
	hasSkip := false
	hasReducedProbability := false

	ast.Inspect(node, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.SelectorExpr:
			hasSkip = hasSkip || value.Sel.Name == skipByProbabilityName
			hasReducedProbability = hasReducedProbability || value.Sel.Name == testProbTenthName || value.Sel.Name == testProbQuarterName
		case *ast.Ident:
			hasSkip = hasSkip || value.Name == skipByProbabilityName
			hasReducedProbability = hasReducedProbability || value.Name == testProbTenthName || value.Name == testProbQuarterName
		}

		return true
	})

	return hasSkip && hasReducedProbability
}

func IsUnder(filePath, directory string) bool {
	filePath = strings.TrimPrefix(filePath, "./")
	directory = strings.TrimSuffix(directory, "/")

	return filePath == directory || strings.HasPrefix(filePath, directory+"/")
}
