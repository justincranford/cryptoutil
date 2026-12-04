// Copyright (c) 2025-2026 Justin Cranford.
package no_postgres_in_non_e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

const testPostgresGoFilename = "foo_test.go"

// postgresRunContainerViolationPrefix and postgresRunContainerViolationSuffix are split to avoid
// false-positive self-detection by this linter when scanning its own test file.
var (
	postgresRunContainerViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tcontainer, err := postgres"
	postgresRunContainerViolationSuffix = ".RunContainer(ctx)\n\t_ = container\n\t_ = err\n}\n"
	postgresRunContainerViolation       = postgresRunContainerViolationPrefix + postgresRunContainerViolationSuffix
)

var (
	postgresModuleRunViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tcontainer, err := postgres"
	postgresModuleRunViolationSuffix = "Module.Run(ctx, \"postgres:latest\")\n\t_ = container\n\t_ = err\n}\n"
	postgresModuleRunViolation       = postgresModuleRunViolationPrefix + postgresModuleRunViolationSuffix
)

var (
	postgresDirectRunViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tcontainer, err := postgres"
	postgresDirectRunViolationSuffix = ".Run(ctx, \"postgres:latest\")\n\t_ = container\n\t_ = err\n}\n"
	postgresDirectRunViolation       = postgresDirectRunViolationPrefix + postgresDirectRunViolationSuffix
)

var (
	newPostgresHelperViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tdb := cryptoutilTestingTestdb"
	newPostgresHelperViolationSuffix = ".NewPostgresTestContainer(ctx, t)\n\t_ = db\n}\n"
	newPostgresHelperViolation       = newPostgresHelperViolationPrefix + newPostgresHelperViolationSuffix
)

var (
	requireNewPostgresViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tdb := cryptoutilTestingTestdb"
	requireNewPostgresViolationSuffix = ".RequireNewPostgresTestContainer(ctx, t, &m{})\n\t_ = db\n}\n"
	requireNewPostgresViolation       = requireNewPostgresViolationPrefix + requireNewPostgresViolationSuffix
)

var (
	startPostgresViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\t_, _, err := cryptoutilSharedContainer."
	startPostgresViolationSuffix = "StartPostgres(ctx, telemetry, \"db\", \"user\", \"password\")\n\t_ = err\n}\n"
	startPostgresViolation       = startPostgresViolationPrefix + startPostgresViolationSuffix
)

var (
	provisionDatabaseViolationPrefix = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\t_, _, err := provision"
	provisionDatabaseViolationSuffix = "Database(ctx, basic, settings)\n\t_ = err\n}\n"
	provisionDatabaseViolation       = provisionDatabaseViolationPrefix + provisionDatabaseViolationSuffix
)

var cleanUnitTestContent = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\tdb := test_help_db.NewInMemorySQLiteDB(t)\n\t_ = db\n}\n"

var commentedOutViolationContent = "package repo_test\n\nfunc TestFoo(t *testing.T) {\n\t// postgres.RunContainer(ctx) -- do not use\n}\n"

var e2eBuildTagContent = "//go:build e2e\n\npackage repo_test\n\nfunc TestFoo(t *testing.T) {\n\tcontainer, err := postgres.RunContainer(ctx)\n\t_ = container\n\t_ = err\n}\n"

func TestCheckFile_Violations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		content   string
		wantCount int
	}{
		{
			name:      "postgres.RunContainer violation",
			content:   postgresRunContainerViolation,
			wantCount: 1,
		},
		{
			name:      "postgresModule.Run violation",
			content:   postgresModuleRunViolation,
			wantCount: 1,
		},
		{
			name:      "postgres.Run violation",
			content:   postgresDirectRunViolation,
			wantCount: 1,
		},
		{
			name:      "NewPostgresTestContainer violation",
			content:   newPostgresHelperViolation,
			wantCount: 1,
		},
		{
			name:      "RequireNewPostgresTestContainer violation",
			content:   requireNewPostgresViolation,
			wantCount: 1,
		},
		{
			name:      "StartPostgres violation",
			content:   startPostgresViolation,
			wantCount: 1,
		},
		{
			name:      "provisionDatabase violation",
			content:   provisionDatabaseViolation,
			wantCount: 1,
		},
		{
			name:      "clean SQLite unit test - no violation",
			content:   cleanUnitTestContent,
			wantCount: 0,
		},
		{
			name:      "commented-out postgres call - no violation",
			content:   commentedOutViolationContent,
			wantCount: 0,
		},
		{
			name:      "file with //go:build e2e tag - allowed",
			content:   e2eBuildTagContent,
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmpFile, err := os.CreateTemp(t.TempDir(), "*_test.go")
			require.NoError(t, err)

			_, err = tmpFile.WriteString(tc.content)
			require.NoError(t, err)

			require.NoError(t, tmpFile.Close())

			violations := CheckFile(tmpFile.Name())
			require.Len(t, violations, tc.wantCount)
		})
	}
}

func TestCheckFiles_NoFiles(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err := CheckFiles(logger, []string{})
	require.NoError(t, err)
}

func TestCheckFiles_WithViolation(t *testing.T) {
	t.Parallel()

	tmpFile, err := os.CreateTemp(t.TempDir(), "*_test.go")
	require.NoError(t, err)

	_, err = tmpFile.WriteString(postgresRunContainerViolation)
	require.NoError(t, err)

	require.NoError(t, tmpFile.Close())

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err = CheckFiles(logger, []string{tmpFile.Name()})
	require.Error(t, err)
	require.Contains(t, err.Error(), "violation")
}

func TestCheckInDir_SkipsE2EFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	filePath := filepath.Join(dir, "foo_e2e_test.go")

	err := os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err = CheckInDir(logger, dir)
	require.NoError(t, err)
}

func TestCheckInDir_FlagsIntegrationFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	filePath := filepath.Join(dir, "foo_integration_test.go")

	err := os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err = CheckInDir(logger, dir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "violation")
}

func TestCheckInDir_SkipsAllowedPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		dirPath  string
		filename string
	}{
		{"container error-path tests", "shared/container", "container_error_paths_test.go"},
		{"PostgreSQL linter fixture", "internal/apps-tools/cicd_lint/lint_fitness/no_postgres_in_non_e2e", "no_postgres_in_non_e2e_test.go"},
		{"database linter fixture", "internal/apps-tools/cicd_lint/lint_fitness/no_unit_test_real_db", "no_unit_test_real_db_test.go"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			subDir := filepath.Join(dir, filepath.FromSlash(tc.dirPath))

			err := os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions)
			require.NoError(t, err)

			filePath := filepath.Join(subDir, tc.filename)

			err = os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			logger := cryptoutilCmdCicdCommon.NewLogger("test")
			err = CheckInDir(logger, dir)
			require.NoError(t, err)
		})
	}
}

func TestCheckInDir_FlagsOtherFitnessTest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	subDir := filepath.Join(dir, filepath.FromSlash("internal/apps-tools/cicd_lint/lint_fitness/some_linter"))
	require.NoError(t, os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions))

	filePath := filepath.Join(subDir, testPostgresGoFilename)
	require.NoError(t, os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.FilePermissionsDefault))

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), dir)

	require.ErrorContains(t, err, "found 1 PostgreSQL container violation(s)")
}

func TestCheckInDir_FlagsOtherSharedContainerTest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	subDir := filepath.Join(dir, filepath.FromSlash("shared/container"))
	require.NoError(t, os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions))

	filePath := filepath.Join(subDir, testPostgresGoFilename)
	require.NoError(t, os.WriteFile(filePath, []byte(startPostgresViolation), cryptoutilSharedMagic.FilePermissionsDefault))

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), dir)

	require.ErrorContains(t, err, "found 1 PostgreSQL container violation(s)")
}

func TestCheckInDir_FlagsSharedDatabasePath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	subDir := filepath.Join(dir, filepath.FromSlash("shared/database"))
	require.NoError(t, os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions))

	filePath := filepath.Join(subDir, testPostgresGoFilename)
	require.NoError(t, os.WriteFile(filePath, []byte(startPostgresViolation), cryptoutilSharedMagic.FilePermissionsDefault))

	err := CheckInDir(cryptoutilCmdCicdCommon.NewLogger(t.Name()), dir)

	require.ErrorContains(t, err, "found 1 PostgreSQL container violation(s)")
}

func TestCheckInDir_FlagsBusinesslogicFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	subDir := filepath.Join(dir, filepath.FromSlash("service/server/businesslogic"))

	err := os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions)
	require.NoError(t, err)

	filePath := filepath.Join(subDir, testPostgresGoFilename)

	err = os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	err = CheckInDir(logger, dir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "violation")
}

func TestCheckInDir_SkipsGitAndVendorDirs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dirName string
	}{
		{"git dir", cryptoutilSharedMagic.CICDExcludeDirGit},
		{"vendor dir", cryptoutilSharedMagic.CICDExcludeDirVendor},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			subDir := filepath.Join(dir, tc.dirName)

			err := os.MkdirAll(subDir, cryptoutilSharedMagic.DirPermissions)
			require.NoError(t, err)

			filePath := filepath.Join(subDir, testPostgresGoFilename)

			err = os.WriteFile(filePath, []byte(postgresRunContainerViolation), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			logger := cryptoutilCmdCicdCommon.NewLogger("test")
			err = CheckInDir(logger, dir)
			require.NoError(t, err)
		})
	}
}

func TestHasE2EBuildTag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "has //go:build e2e",
			content: "//go:build e2e\n\npackage foo\n",
			want:    true,
		},
		{
			name:    "has //go:build integration,e2e",
			content: "//go:build integration,e2e\n\npackage foo\n",
			want:    true,
		},
		{
			name:    "no build tag",
			content: "package foo\n\nfunc TestFoo() {}\n",
			want:    false,
		},
		{
			name:    "build tag after first maxBuildTagLines lines - not detected",
			content: fmt.Sprintf("%s\n//go:build e2e\n", generateLines(maxBuildTagLines+1)),
			want:    false,
		},
		{
			name:    "unrelated build tag",
			content: "//go:build integration\n\npackage foo\n",
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := hasE2EBuildTag(tc.content)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestCheckFile_ReadError(t *testing.T) {
	t.Parallel()

	violations := CheckFile("/nonexistent/path/totally_missing_test.go")

	require.Len(t, violations, 1)
	require.Contains(t, violations[0], "error reading file")
}

func TestCheckInDir_WalkError(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")

	err := CheckInDir(logger, "/nonexistent/directory/that/does/not/exist")

	require.Error(t, err)
}

// generateLines creates a string with n empty comment lines.
func generateLines(n int) string {
	result := ""

	for i := range n {
		result += fmt.Sprintf("// line %d\n", i+1)
	}

	return result
}

// Sequential: uses os.Chdir (global process state, cannot run in parallel).
