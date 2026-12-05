// Copyright (c) 2025-2026 Justin Cranford.
package regression_support

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const (
	internalKeepTestPath = "internal/keep_test.go"
	cicdLintDirectory    = "internal/apps-tools/cicd_lint"
	internalDirectory    = "internal"
	testSampleFile       = "sample_test.go"
	nestedGitMarkerPath  = "internal/nested/.git"
	nestedIgnoredPath    = "internal/nested/ignored_test.go"
)

func TestScanTestFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		files          fs.FS
		include        func(string) bool
		wantFiles      int
		wantViolations int
		wantError      bool
	}{
		{
			name: "parses only included test files",
			files: fstest.MapFS{
				internalKeepTestPath:    &fstest.MapFile{Data: []byte("package sample\n")},
				"internal/skip_test.go": &fstest.MapFile{Data: []byte("package sample\n")},
				"internal/source.go":    &fstest.MapFile{Data: []byte("not Go source")},
			},
			include:   func(filePath string) bool { return filePath == internalKeepTestPath },
			wantFiles: 1,
		},
		{
			name: "reports parse errors and continues",
			files: fstest.MapFS{
				"internal/bad_test.go":  &fstest.MapFile{Data: []byte("package")},
				"internal/good_test.go": &fstest.MapFile{Data: []byte("package sample\n")},
			},
			wantFiles:      1,
			wantViolations: 1,
		},
		{
			name: "skips generated and dependency directories",
			files: fstest.MapFS{
				"vendor/dependency/ignored_test.go": &fstest.MapFile{Data: []byte("package sample\n")},
				"internal/build/ignored_test.go":    &fstest.MapFile{Data: []byte("package sample\n")},
				nestedGitMarkerPath:                 &fstest.MapFile{Data: []byte("gitdir: elsewhere")},
				nestedIgnoredPath:                   &fstest.MapFile{Data: []byte("package sample\n")},
				"internal/kept_test.go":             &fstest.MapFile{Data: []byte("package sample\n")},
			},
			wantFiles: 1,
		},
		{
			name: "skips dangling repository marker",
			files: danglingGitMarkerFS{fstest.MapFS{
				nestedGitMarkerPath:  &fstest.MapFile{Mode: fs.ModeSymlink},
				nestedIgnoredPath:    &fstest.MapFile{Data: []byte("package sample\n")},
				internalKeepTestPath: &fstest.MapFile{Data: []byte("package sample\n")},
			}},
			wantFiles: 1,
		},
		{
			name:      "missing root reports walk error",
			files:     missingRootFS{},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var visited int

			violations, err := ScanTestFiles(tc.files, tc.include, func(file TestFile) []Violation {
				visited++

				return nil
			})

			if tc.wantError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantFiles, visited)
			require.Len(t, violations, tc.wantViolations)

			if tc.wantViolations > 0 {
				require.Contains(t, violations[0].Message, "parse Go test file")
			}
		})
	}
}

func TestReport_QuietIncludesViolation(t *testing.T) {
	t.Parallel()

	const violationMessage = "bad"

	var output bytes.Buffer

	logger := cryptoutilCmdCicdCommon.NewQuietLoggerWithWriter(t.Name(), &output)

	err := Report(logger, "sample-check", []Violation{{Path: testSampleFile, Message: violationMessage}})
	require.Error(t, err)
	require.Contains(t, output.String(), "sample-check: "+testSampleFile+": "+violationMessage)
}

func TestScanTestFiles_PropagatesWalkErrors(t *testing.T) {
	t.Parallel()

	fsys := failingFS{}
	violations, err := ScanTestFiles(fsys, nil, func(_ TestFile) []Violation {
		return nil
	})

	require.Error(t, err)
	require.Empty(t, violations)
}

type failingFS struct{}

func (failingFS) Open(string) (fs.File, error) {
	return nil, fs.ErrPermission
}

type missingRootFS struct{}

func (missingRootFS) Open(string) (fs.File, error) {
	return nil, fs.ErrNotExist
}

type danglingGitMarkerFS struct {
	fstest.MapFS
}

func (f danglingGitMarkerFS) Stat(name string) (fs.FileInfo, error) {
	if name == nestedGitMarkerPath {
		return nil, fs.ErrNotExist
	}

	return fs.Stat(f.MapFS, name)
}

func TestReport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		violations []Violation
		wantError  bool
	}{
		{name: "clean", wantError: false},
		{name: "violation", violations: []Violation{{Path: testSampleFile, Message: "bad"}}, wantError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := Report(cryptoutilCmdCicdCommon.NewLogger(t.Name()), "sample", tc.violations)
			if tc.wantError {
				require.Error(t, err)
				require.Contains(t, err.Error(), "sample found 1 violation")

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestIsUnder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		filePath  string
		directory string
		want      bool
	}{
		{name: "same directory", filePath: cicdLintDirectory + "/a_test.go", directory: cicdLintDirectory, want: true},
		{name: "nested directory", filePath: cicdLintDirectory + "/lint/a_test.go", directory: cicdLintDirectory, want: true},
		{name: "similar prefix", filePath: "internal/apps-tools/cicd_linter/a_test.go", directory: cicdLintDirectory, want: false},
		{name: "outside", filePath: "cmd/a_test.go", directory: cicdLintDirectory, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, IsUnder(tc.filePath, tc.directory))
		})
	}
}

func TestRequireDir(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		files     fs.FS
		directory string
		wantError bool
	}{
		{name: "present", files: fstest.MapFS{internalDirectory + "/file.go": &fstest.MapFile{Data: []byte("package sample\n")}}, directory: internalDirectory},
		{name: "missing", files: missingRootFS{}, directory: internalDirectory, wantError: true},
		{name: "not a directory", files: fstest.MapFS{internalDirectory: &fstest.MapFile{Data: []byte("file")}}, directory: internalDirectory, wantError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := RequireDir(tc.files, tc.directory)
			if tc.wantError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestFindProjectRoot(t *testing.T) {
	t.Parallel()

	projectRoot := t.TempDir()
	nestedDir := filepath.Join(projectRoot, "internal", "sample")
	require.NoError(t, os.MkdirAll(nestedDir, cryptoutilSharedMagic.DirPermissions))
	require.NoError(t, os.WriteFile(filepath.Join(projectRoot, "go.mod"), []byte("module sample\n"), cryptoutilSharedMagic.FilePermissionsDefault))

	root, err := FindProjectRoot(func() (string, error) {
		return nestedDir, nil
	})
	require.NoError(t, err)
	require.Equal(t, projectRoot, root)

	_, err = FindProjectRoot(func() (string, error) {
		return nestedDir, fs.ErrPermission
	})
	require.ErrorContains(t, err, "get working directory")

	_, err = FindProjectRoot(func() (string, error) {
		return filepath.Join(t.TempDir(), "missing"), nil
	})
	require.ErrorContains(t, err, "go.mod not found")
}

func TestImportedPackageNameAndSelectorCall(t *testing.T) {
	t.Parallel()

	source := `package sample
import operatingSystem "os"
func example() { operatingSystem.Chdir(".") }
`
	file, err := parser.ParseFile(token.NewFileSet(), testSampleFile, source, 0)
	require.NoError(t, err)
	require.Equal(t, "operatingSystem", ImportedPackageName(file, "os"))
	require.Empty(t, ImportedPackageName(file, "time"))

	var call *ast.CallExpr

	ast.Inspect(file, func(node ast.Node) bool {
		if found, ok := node.(*ast.CallExpr); ok {
			call = found
		}

		return true
	})

	require.NotNil(t, call)
	require.True(t, IsSelectorCall(call, "operatingSystem", "Chdir"))
	require.False(t, IsSelectorCall(call, "os", "Chdir"))
	require.False(t, IsSelectorCall(&ast.CallExpr{Fun: ast.NewIdent("example")}, "os", "Chdir"))
}

func TestRSAKeySizeHelpers(t *testing.T) {
	t.Parallel()

	source := `package sample
import rsaPackage "crypto/rsa"
func TestRSA(t *testing.T) {
    _, _ = rsaPackage.GenerateKey(nil, cryptoutilSharedMagic.RSAKeySize4096)
    _, _ = GenerateRSAKeyPair(rsaBits)
    _, _ = provider.generateRSAKeyPair(cryptoutilSharedMagic.RSAKeySize3072)
}
`
	file, err := parser.ParseFile(token.NewFileSet(), testSampleFile, source, 0)
	require.NoError(t, err)

	var callArguments []ast.Expr

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		if argument, found := RSAKeySizeArgument(call, file); found {
			callArguments = append(callArguments, argument)
		}

		return true
	})
	require.Len(t, callArguments, 3)
	require.True(t, HasNamedRSAKeySize(callArguments[0]))
	require.True(t, IsHighRSAKeySize(callArguments[0]))
	require.True(t, HasNamedRSAKeySize(callArguments[1]))
	require.False(t, IsHighRSAKeySize(callArguments[1]))
	require.True(t, IsHighRSAKeySize(callArguments[2]))

	require.False(t, IsHighRSAKeySize(ast.NewIdent("cryptoutilSharedMagic.RSAKeySize2048")))
	require.True(t, IsHighRSAKeySize(&ast.BasicLit{Kind: token.INT, Value: "3072"}))
	require.True(t, HasHighRSAKeySize(file))
	require.False(t, HasProbabilityGate(file))
}
