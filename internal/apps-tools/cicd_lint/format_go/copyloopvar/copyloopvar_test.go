// Copyright (c) 2025-2026 Justin Cranford.
package copyloopvar

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

const testGoContentInvalid = "package main\n\nfunc main() {\n\tthis is not valid go code\n}\n"

func TestFix_RepositoryBoundaryFailure(t *testing.T) {
	t.Parallel()

	injectedErr := errors.New("marker inspection failed")
	processed, modified, fixed, err := fixWithScan(
		cryptoutilCmdCicdCommon.NewLogger(t.Name()), t.TempDir(), testGoVersion122,
		func(string, string) (bool, error) { return false, injectedErr },
	)
	require.ErrorIs(t, err, injectedErr)
	require.ErrorContains(t, err, "inspect repository scan boundary")
	require.Zero(t, processed)
	require.Zero(t, modified)
	require.Zero(t, fixed)
}

const (
	testGoVersion122  = "go1.22"
	testGoVersion1220 = "go1.22.0"
	testGoVersion1261 = "go1.26.1"
	testGoVersion121  = "go1.21"
	testGoVersion1215 = "go1.21.5"
	testGoVersion120  = "go1.20"
)

func TestIsGoVersionSupported(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		version   string
		supported bool
	}{
		{testGoVersion122, testGoVersion122, true},
		{testGoVersion1220, testGoVersion1220, true},
		{testGoVersion1261, testGoVersion1261, true},
		{testGoVersion121, testGoVersion121, false},
		{testGoVersion1215, testGoVersion1215, false},
		{testGoVersion120, testGoVersion120, false},
		{cryptoutilSharedMagic.DevSetupTestInvalidName, cryptoutilSharedMagic.DevSetupTestInvalidName, false},
		{cryptoutilSharedMagic.EMPTY, "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := IsGoVersionSupported(tc.version)
			require.Equal(t, tc.supported, result)
		})
	}
}

func TestIsLoopVarCopy(t *testing.T) {
	t.Parallel()

	// This is a unit test for the isLoopVarCopy function.
	// We test the function logic indirectly through fixCopyLoopVarInFile.
	// Direct AST testing would be more complex.
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	// File with no loop var copy.
	content := `package main

func main() {
	items := []int{1, 2, 3}
	for _, v := range items {
		println(v)
	}
}
`
	err := os.WriteFile(testFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed, "File should not be changed")
	require.Equal(t, 0, fixes, "Should have no fixes")
}

const testGoContentWithLoopVarCopy = `package main

func main() {
	items := []int{1, 2, 3}
	for _, v := range items {
		v := v
		println(v)
	}
}
`

func TestFixCopyLoopVarInFile_WithLoopVarCopy(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	// File with loop var copy pattern.
	err := os.WriteFile(testFile, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.True(t, changed, "File should be changed")
	require.Equal(t, 1, fixes, "Should have 1 fix")

	// Verify the file was modified.
	modifiedContent, err := os.ReadFile(testFile)
	require.NoError(t, err)
	require.NotContains(t, string(modifiedContent), "v := v", "File should not contain loop var copy")
}

func TestFixCopyLoopVarInFile_ParseError(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "invalid.go")

	// Invalid Go syntax.
	err := os.WriteFile(testFile, []byte(testGoContentInvalid), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.Error(t, err)
	require.False(t, changed)
	require.Equal(t, 0, fixes)
	require.Contains(t, err.Error(), "failed to parse file")
}

func TestFixCopyLoopVarInFile_EmptyBody(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	// Loop with empty body.
	content := `package main

func main() {
	items := []int{1, 2, 3}
	for _, v := range items {
	}
}
`
	err := os.WriteFile(testFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, 0, fixes)
}

func TestFixCopyLoopVar_UnsupportedVersion(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, tmpDir, "go1.21")

	require.NoError(t, err)
	require.Equal(t, 0, processed, "Should process 0 files")
	require.Equal(t, 0, modified, "Should modify 0 files")
	require.Equal(t, 0, issuesFixed, "Should fix 0 issues")
}

func TestFixCopyLoopVar_SupportedVersion(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	// Create a Go file with loop var copy.
	testFile := filepath.Join(tmpDir, "test.go")
	err := os.WriteFile(testFile, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, tmpDir, "go1.22")

	require.NoError(t, err)
	require.Equal(t, 1, processed, "Should process 1 file")
	require.Equal(t, 1, modified, "Should modify 1 file")
	require.Equal(t, 1, issuesFixed, "Should fix 1 issue")
}

func TestFixCopyLoopVar_WalkError(t *testing.T) {
	t.Parallel()

	rootDir := filepath.Join(t.TempDir(), "missing")

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, rootDir, testGoVersion122)

	require.ErrorContains(t, err, "failed to walk directory")
	require.Zero(t, processed)
	require.Zero(t, modified)
	require.Zero(t, issuesFixed)
}

func TestFixCopyLoopVar_ParseError(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	testFile := filepath.Join(rootDir, "invalid.go")
	err := os.WriteFile(testFile, []byte(testGoContentInvalid), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, rootDir, testGoVersion122)

	require.ErrorContains(t, err, "failed to process")
	require.Zero(t, processed)
	require.Zero(t, modified)
	require.Zero(t, issuesFixed)
}

func TestFixInFile_WriteErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		createFn  func(string) (io.WriteCloser, error)
		printFn   func(io.Writer, *token.FileSet, any) error
		wantError string
	}{
		{
			name: "create error",
			createFn: func(string) (io.WriteCloser, error) {
				return nil, errors.New("injected create failure")
			},
			printFn:   func(io.Writer, *token.FileSet, any) error { return nil },
			wantError: "failed to create file",
		},
		{
			name: "write error",
			createFn: func(string) (io.WriteCloser, error) {
				return &discardWriteCloser{}, nil
			},
			printFn: func(io.Writer, *token.FileSet, any) error {
				return errors.New("injected write failure")
			},
			wantError: "failed to write file",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testFile := filepath.Join(t.TempDir(), "source.go")
			err := os.WriteFile(testFile, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			changed, fixes, err := fixInFile(testFile, tc.createFn, tc.printFn)

			require.ErrorContains(t, err, tc.wantError)
			require.False(t, changed)
			require.Equal(t, 1, fixes)
		})
	}
}

type discardWriteCloser struct{}

func (*discardWriteCloser) Write(p []byte) (int, error) {
	return len(p), nil
}

func (*discardWriteCloser) Close() error {
	return nil
}

func TestFixCopyLoopVar_SkipsGeneratedFileNames(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	generatedFile := filepath.Join(rootDir, "openapi_gen_ignored.go")
	err := os.WriteFile(generatedFile, []byte(testGoContentInvalid), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, rootDir, testGoVersion122)

	require.NoError(t, err)
	require.Zero(t, processed)
	require.Zero(t, modified)
	require.Zero(t, issuesFixed)
}

func TestFixCopyLoopVar_SkipsExcludedDirectories(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	for _, excludedDir := range cryptoutilSharedMagic.DirectoryNameExclusions {
		directory := filepath.Join(tmpDir, filepath.FromSlash(excludedDir))
		err := os.MkdirAll(directory, cryptoutilSharedMagic.CICDTempDirPermissions)
		require.NoError(t, err)

		err = os.WriteFile(filepath.Join(directory, "excluded.go"), []byte(testGoContentLhsNotRhs), cryptoutilSharedMagic.CacheFilePermissions)
		require.NoError(t, err)
	}

	err := os.WriteFile(filepath.Join(tmpDir, "included.go"), []byte(testGoContentLhsNotRhs), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, tmpDir, "go1.22")

	require.NoError(t, err)
	require.Equal(t, 1, processed, "Should process only the file outside excluded directories")
	require.Zero(t, modified)
	require.Zero(t, issuesFixed)
}

func TestFixCopyLoopVar_PreservesNestedMachineOwnedDirectories(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dirName string
	}{
		{name: "git", dirName: cryptoutilSharedMagic.CICDExcludeDirGit},
		{name: "hidden worktree container", dirName: cryptoutilSharedMagic.CICDExcludeDirDotWorktree},
		{name: "worktree container", dirName: cryptoutilSharedMagic.CICDExcludeDirWorktree},
		{name: cryptoutilSharedMagic.CICDExcludeDirVendor, dirName: cryptoutilSharedMagic.CICDExcludeDirVendor},
		{name: cryptoutilSharedMagic.CICDExcludeDirTestOutput, dirName: cryptoutilSharedMagic.CICDExcludeDirTestOutput},
		{name: "Python virtual environment", dirName: cryptoutilSharedMagic.CICDExcludeDirVenv},
		{name: "Node.js dependencies", dirName: cryptoutilSharedMagic.CICDExcludeDirNodeModules},
		{name: "workflow reports", dirName: cryptoutilSharedMagic.CICDExcludeDirWorkflowReports},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			realFile := filepath.Join(rootDir, "real.go")

			excludedFile := filepath.Join(rootDir, "nested", "ordinary-container", tc.dirName, "nested", "excluded.go")
			for _, path := range []string{realFile, excludedFile} {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), cryptoutilSharedMagic.CICDTempDirPermissions))
				require.NoError(t, os.WriteFile(path, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions))
			}

			excludedOriginal, err := os.ReadFile(excludedFile)
			require.NoError(t, err)

			processed, modified, issuesFixed, err := Fix(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir, "go1.22")

			require.NoError(t, err)
			require.Equal(t, 1, processed)
			require.Equal(t, 1, modified)
			require.Equal(t, 1, issuesFixed)

			realResult, err := os.ReadFile(realFile)
			require.NoError(t, err)
			require.NotContains(t, string(realResult), "v := v")

			excludedResult, err := os.ReadFile(excludedFile)
			require.NoError(t, err)
			require.Equal(t, excludedOriginal, excludedResult)
		})
	}
}

func TestFixCopyLoopVar_PreservesNestedCheckoutContents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		markerIsDir bool
	}{
		{name: "git marker file"},
		{name: "git marker directory", markerIsDir: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := t.TempDir()
			realFile := filepath.Join(rootDir, "real.go")
			checkoutDir := filepath.Join(rootDir, "ordinary-named-checkout")
			checkoutFile := filepath.Join(checkoutDir, "excluded.go")
			require.NoError(t, os.MkdirAll(checkoutDir, cryptoutilSharedMagic.CICDTempDirPermissions))

			gitMarkerPath := filepath.Join(checkoutDir, cryptoutilSharedMagic.CICDExcludeDirGit)
			if tc.markerIsDir {
				require.NoError(t, os.Mkdir(gitMarkerPath, cryptoutilSharedMagic.CICDTempDirPermissions))
			} else {
				require.NoError(t, os.WriteFile(gitMarkerPath, []byte("gitdir: ../.git/worktrees/ordinary-named-checkout"), cryptoutilSharedMagic.CacheFilePermissions))
			}

			for _, path := range []string{realFile, checkoutFile} {
				require.NoError(t, os.WriteFile(path, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions))
			}

			checkoutOriginal, err := os.ReadFile(checkoutFile)
			require.NoError(t, err)

			processed, modified, issuesFixed, err := Fix(cryptoutilCmdCicdCommon.NewLogger(t.Name()), rootDir, "go1.22")

			require.NoError(t, err)
			require.Equal(t, 1, processed)
			require.Equal(t, 1, modified)
			require.Equal(t, 1, issuesFixed)

			realResult, err := os.ReadFile(realFile)
			require.NoError(t, err)
			require.NotContains(t, string(realResult), "v := v")

			checkoutResult, err := os.ReadFile(checkoutFile)
			require.NoError(t, err)
			require.Equal(t, checkoutOriginal, checkoutResult)
		})
	}
}

func TestFixCopyLoopVar_SelectedWorktreeRootsRemainScannable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: cryptoutilSharedMagic.CICDExcludeDirDotWorktree},
		{name: cryptoutilSharedMagic.CICDExcludeDirWorktree},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootDir := filepath.Join(t.TempDir(), tc.name)
			require.NoError(t, os.MkdirAll(rootDir, cryptoutilSharedMagic.CICDTempDirPermissions))
			require.NoError(t, os.WriteFile(
				filepath.Join(rootDir, cryptoutilSharedMagic.CICDExcludeDirGit),
				[]byte("gitdir: ../.git/worktrees/selected"),
				cryptoutilSharedMagic.FilePermissionsDefault,
			))
			sourceFile := filepath.Join(rootDir, "source.go")
			require.NoError(t, os.WriteFile(
				sourceFile,
				[]byte(testGoContentWithLoopVarCopy),
				cryptoutilSharedMagic.CacheFilePermissions,
			))

			processed, modified, issuesFixed, err := Fix(
				cryptoutilCmdCicdCommon.NewLogger(t.Name()),
				rootDir,
				testGoVersion122,
			)

			require.NoError(t, err)
			require.Equal(t, 1, processed)
			require.Equal(t, 1, modified)
			require.Equal(t, 1, issuesFixed)

			result, err := os.ReadFile(sourceFile)
			require.NoError(t, err)
			require.NotContains(t, string(result), "v := v")
		})
	}
}

func TestFixCopyLoopVar_EmptyDir(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	processed, modified, issuesFixed, err := Fix(logger, tmpDir, "go1.22")

	require.NoError(t, err)
	require.Equal(t, 0, processed, "Should process 0 files")
	require.Equal(t, 0, modified, "Should modify 0 files")
	require.Equal(t, 0, issuesFixed, "Should fix 0 issues")
}

// TestIsGoVersionSupported_AtoisErrors tests strconv.Atoi error paths in isGoVersionSupported.
func TestIsGoVersionSupported_AtoisErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		version   string
		supported bool
	}{
		{"major_atoi_error", "abc.1", false},
		{"minor_atoi_error", "1.abc", false},
		{"too_few_parts", "1", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := IsGoVersionSupported(tc.version)
			require.Equal(t, tc.supported, result)
		})
	}
}

// testGoContentKeyCopy is a Go file with a range-over-map loop using key copy.
const testGoContentKeyCopy = `package main

func main() {
m := map[string]int{"a": 1, "b": 2}
for k := range m {
k := k
_ = k
}
}
`

// testGoContentLhsNotRhs is a Go file with a loop where lhs := rhs but lhs != rhs name.
const testGoContentLhsNotRhs = `package main

func main() {
items := []int{1, 2, 3}
for _, v := range items {
x := v
println(x)
}
}
`

// testGoContentOuterVarShadow is a Go file where x := x in range but x is not a range variable.
const testGoContentOuterVarShadow = `package main

func main() {
x := 42
items := []int{1, 2, 3}
for _, v := range items {
x := x
println(x, v)
}
}
`

// TestFixCopyLoopVarInFile_KeyCopy tests the key-copy path in isLoopVarCopy.
func TestFixCopyLoopVarInFile_KeyCopy(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	err := os.WriteFile(testFile, []byte(testGoContentKeyCopy), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.True(t, changed, "File should be changed (key copy should be removed)")
	require.Equal(t, 1, fixes, "Should have 1 fix for key copy")
}

// TestFixCopyLoopVarInFile_LhsNotRhs tests isLoopVarCopy returning false when lhs != rhs.
func TestFixCopyLoopVarInFile_LhsNotRhs(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	err := os.WriteFile(testFile, []byte(testGoContentLhsNotRhs), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed, "File should not be changed (lhs != rhs is not a copy)")
	require.Equal(t, 0, fixes, "Should have no fixes")
}

// TestFixCopyLoopVarInFile_OuterVarShadow tests isLoopVarCopy returning false
// when x := x is inside a range but x is not a range variable (outer scope shadow).
func TestFixCopyLoopVarInFile_OuterVarShadow(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	err := os.WriteFile(testFile, []byte(testGoContentOuterVarShadow), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed, "File should not be changed (x is not a range variable)")
	require.Equal(t, 0, fixes, "Should have no fixes")
}

// testGoContentSelfAssign has v = v (assignment not :=) in a range loop.
const testGoContentSelfAssign = `package main

func main() {
items := []int{1, 2, 3}
for _, v := range items {
v = v
println(v)
}
}
`

// testGoContentRhsIsIndex has v := items[0] inside a range (RHS is not an Ident).
const testGoContentRhsIsIndex = `package main

func main() {
items := []int{1, 2, 3}
for _, v := range items {
v := items[0]
println(v)
}
}
`

// TestFixCopyLoopVarInFile_SelfAssignment tests isLoopVarCopy returning false
// when the statement uses = (ASSIGN) not := (DEFINE).
func TestFixCopyLoopVarInFile_SelfAssignment(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	err := os.WriteFile(testFile, []byte(testGoContentSelfAssign), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed, "File should not be changed (v = v uses ASSIGN not DEFINE)")
	require.Equal(t, 0, fixes, "Should have no fixes for plain assignment")
}

// TestFixCopyLoopVarInFile_RhsIsNotIdent tests isLoopVarCopy returning false
// when RHS is not an identifier (e.g., index expression).
func TestFixCopyLoopVarInFile_RhsIsNotIdent(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	err := os.WriteFile(testFile, []byte(testGoContentRhsIsIndex), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	changed, fixes, err := FixInFile(logger, testFile)

	require.NoError(t, err)
	require.False(t, changed, "File should not be changed (RHS is index expression, not Ident)")
	require.Equal(t, 0, fixes, "Should have no fixes when RHS is not Ident")
}

// TestFixCopyLoopVarInFile_ReadOnlyFile tests that fixCopyLoopVarInFile
// returns an error when the file has loop var copies but cannot be written.
func TestFixCopyLoopVarInFile_ReadOnlyFile(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	// Create file with loop var copy content.
	err := os.WriteFile(testFile, []byte(testGoContentWithLoopVarCopy), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	changed, fixes, err := fixInFile(
		testFile,
		func(string) (io.WriteCloser, error) {
			return nil, errors.New("permission denied")
		},
		func(io.Writer, *token.FileSet, any) error {
			return nil
		},
	)

	require.Error(t, err, "fixCopyLoopVarInFile should fail when file is read-only")
	require.False(t, changed, "Should return false when error occurs")
	require.Greater(t, fixes, 0, "Should have detected fixes before write error")
	require.Contains(t, err.Error(), "failed to create file")
}

func TestFix_WalkDirError(t *testing.T) {
	t.Parallel()

	rootDir := filepath.Join(t.TempDir(), "missing-root")

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	_, _, _, err := Fix(logger, rootDir, "1.22")
	require.Error(t, err, "Should fail when root directory is missing")
	require.Contains(t, err.Error(), "failed to walk directory")
}

func TestFix_WithSyntaxErrorFile(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	// Create a .go file with syntax errors - FixInFile will fail to parse it.
	goFile := filepath.Join(tmpDir, "bad_syntax.go")
	require.NoError(t, os.WriteFile(goFile, []byte(testGoContentInvalid), cryptoutilSharedMagic.CacheFilePermissions))

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	_, _, _, err := Fix(logger, tmpDir, "1.22")
	require.Error(t, err, "Should fail when a .go file has syntax errors")
	require.Contains(t, err.Error(), "failed to process")
}

func TestIsLoopVarCopy_MultipleAssignTargets(t *testing.T) {
	t.Parallel()

	// Parse a range where the first statement is a multi-assignment (a, b := v, v).
	src := `package foo
func f() {
	for _, v := range []int{1} {
		a, b := v, v
		_ = a
		_ = b
	}
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	require.NoError(t, err)

	var (
		rangeStmt *ast.RangeStmt
		assign    *ast.AssignStmt
	)

	ast.Inspect(file, func(n ast.Node) bool {
		if rs, ok := n.(*ast.RangeStmt); ok {
			rangeStmt = rs
			if len(rs.Body.List) > 0 {
				if as, ok2 := rs.Body.List[0].(*ast.AssignStmt); ok2 {
					assign = as
				}
			}
		}

		return true
	})

	require.NotNil(t, rangeStmt)
	require.NotNil(t, assign)
	// Multi-assign (a, b := v, v) should not be identified as a loop var copy.
	require.False(t, IsLoopVarCopy(rangeStmt, assign), "Multi-assign should return false")
}
