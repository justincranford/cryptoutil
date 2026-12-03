// Copyright (c) 2025-2026 Justin Cranford.
//
//

package config

import (
	"os"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

const (
	testEnvironmentDatabaseURL        = "postgres://envuser:envpass@envhost:5432/envdb"
	testEnvironmentDatabaseURLWithSSL = "postgres://env:pass@envdb:5432/envdb?sslmode=require"
	testEnvironmentPublicPort         = "9999"
	testEnvironmentPublicDNSNames     = "api.example.com,admin.example.com"
	testEnvironmentTrue               = "true"
)

func parseWithTestEnvironment(commandParameters []string, environment map[string]string) (*ServiceFrameworkServerSettings, error) {
	return parseWithFlagSetAndGetenv(
		pflag.NewFlagSet(valueTest, pflag.ContinueOnError),
		commandParameters,
		true,
		func(key string) (string, bool) {
			value, ok := environment[key]

			return value, ok
		},
	)
}

func TestParse_EnvironmentVariables_DatabaseURL(t *testing.T) {
	t.Parallel()

	commandParameters := []string{valueStart}
	s, err := parseWithTestEnvironment(commandParameters, map[string]string{
		databaseURL.Env: testEnvironmentDatabaseURL,
	})
	require.NoError(t, err)
	require.Equal(t, testEnvironmentDatabaseURL, s.DatabaseURL, "environment variable should override default")
}

func TestParse_EnvironmentVariables_BindPublicPort(t *testing.T) {
	t.Parallel()

	commandParameters := []string{valueStart}
	s, err := parseWithTestEnvironment(commandParameters, map[string]string{
		bindPublicPort.Env: testEnvironmentPublicPort,
	})
	require.NoError(t, err)
	require.Equal(t, uint16(9999), s.BindPublicPort, "environment variable should override default")
}

func TestParse_EnvironmentVariables_LogLevel(t *testing.T) {
	t.Parallel()

	commandParameters := []string{valueStart}
	s, err := parseWithTestEnvironment(commandParameters, map[string]string{
		logLevel.Env: "TRACE",
	})
	require.NoError(t, err)
	require.Equal(t, "TRACE", s.LogLevel, "environment variable should override default")
}

func TestParse_EnvironmentVariables_StringSlice(t *testing.T) {
	t.Parallel()

	settings, err := parseWithTestEnvironment([]string{valueStart}, map[string]string{
		tlsPublicDNSNames.Env: testEnvironmentPublicDNSNames,
	})
	require.NoError(t, err)
	require.Equal(t, []string{testEnvironmentPublicDNSNames}, settings.TLSPublicDNSNames)
}

func TestParse_Precedence_FlagOverridesEnvVar(t *testing.T) {
	t.Parallel()

	// Flag should take precedence over environment variable
	commandParameters := []string{valueStart, "--bind-public-port=7777"}
	s, err := parseWithTestEnvironment(commandParameters, map[string]string{
		bindPublicPort.Env: testEnvironmentPublicPort,
	})
	require.NoError(t, err)
	require.Equal(t, uint16(7777), s.BindPublicPort, "flag should override environment variable")
}

func TestResolveFileURL_WithFilePrefix(t *testing.T) {
	t.Parallel()

	// Create temporary file with secret content
	tempFile := t.TempDir() + "/database_url.secret"
	secretContent := "postgres://secretuser:secretpass@secrethost:5432/secretdb"
	err := os.WriteFile(tempFile, []byte(secretContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	// Test file URL resolution
	result := resolveFileURL(cryptoutilSharedMagic.FileURIScheme + tempFile)
	require.Equal(t, secretContent, result, "file URL should resolve to file content")
}

func TestResolveFileURL_WithoutFilePrefix(t *testing.T) {
	t.Parallel()

	// Value without file:// prefix should return unchanged
	result := resolveFileURL("postgres://localhost:5432/db")
	require.Equal(t, "postgres://localhost:5432/db", result, "non-file URL should return unchanged")
}

func TestResolveFileURL_FileNotFound(t *testing.T) {
	t.Parallel()

	// Non-existent file should return original value and log warning
	result := resolveFileURL("file:///nonexistent/path/to/secret")
	require.Equal(t, "file:///nonexistent/path/to/secret", result, "missing file should return original value")
}

func TestResolveFileURL_WhitespaceTrimming(t *testing.T) {
	t.Parallel()

	// Create temporary file with whitespace around content
	tempFile := t.TempDir() + "/whitespace.secret"
	secretContent := "\n\t  postgres://trimmeduser:trimmedpass@trimmedhost:5432/trimmeddb  \t\n"
	err := os.WriteFile(tempFile, []byte(secretContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	// Test whitespace trimming
	result := resolveFileURL(cryptoutilSharedMagic.FileURIScheme + tempFile)
	require.Equal(t, "postgres://trimmeduser:trimmedpass@trimmedhost:5432/trimmeddb", result, "file content should be trimmed")
}

func TestParse_FileURL_DatabaseURL(t *testing.T) {
	t.Parallel()

	// Create temporary file with database URL
	tempFile := t.TempDir() + "/database_url.secret"
	secretContent := "postgres://fileuser:filepass@filehost:5432/filedb"
	err := os.WriteFile(tempFile, []byte(secretContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	// Pass file URL via flag
	commandParameters := []string{valueStart, "--database-url=file://" + tempFile}
	s, err := ParseWithFlagSet(pflag.NewFlagSet(valueTest, pflag.ContinueOnError), commandParameters, true)
	require.NoError(t, err)
	require.Equal(t, secretContent, s.DatabaseURL, "file URL should resolve to file content")
}

func TestParse_Precedence_FullStack(t *testing.T) {
	t.Parallel()

	// Create config file with database URL
	configDir := t.TempDir()
	configFile := configDir + "/config.yml"
	configContent := "database-url: postgres://configuser:configpass@confighost:5432/configdb\n"
	err := os.WriteFile(configFile, []byte(configContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	commandParameters := []string{valueStart, "--config=" + configFile, "--database-url=postgres://flaguser:flagpass@flaghost:5432/flagdb"}
	s, err := parseWithTestEnvironment(commandParameters, map[string]string{
		databaseURL.Env: testEnvironmentDatabaseURL,
	})
	require.NoError(t, err)
	require.Equal(t, "postgres://flaguser:flagpass@flaghost:5432/flagdb", s.DatabaseURL, "flag should have highest precedence")

	// Without flag, env var should override config
	commandParameters = []string{valueStart, "--config=" + configFile}
	s, err = parseWithTestEnvironment(commandParameters, map[string]string{
		databaseURL.Env: testEnvironmentDatabaseURL,
	})
	require.NoError(t, err)
	require.Equal(t, testEnvironmentDatabaseURL, s.DatabaseURL, "env var should override config file")
}
