// Copyright (c) 2025-2026 Justin Cranford.
package docker_secrets

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"

	"github.com/stretchr/testify/require"
)

func TestLintDockerSecrets_NoComposeFiles(t *testing.T) {
	t.Parallel()

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	filesByExtension := map[string][]string{}

	err := Check(logger, filesByExtension)
	require.NoError(t, err, "lint should pass with no compose files")
}

func TestLintDockerSecrets_ValidComposeFile(t *testing.T) {
	t.Parallel()

	// Create temp dir with valid compose file using Docker secrets.
	tempDir := t.TempDir()
	composeFile := filepath.Join(tempDir, cryptoutilSharedMagic.DOCKER_COMPOSE_YML)

	validContent := `version: '3.8'
services:
  app:
    image: myapp:latest
    secrets:
      - postgres_password
    environment:
      POSTGRES_PASSWORD_FILE: /run/secrets/postgres_password

secrets:
  postgres_password:
    file: ./secrets/postgres_password.secret
`
	err := os.WriteFile(composeFile, []byte(validContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")
	filesByExtension := map[string][]string{
		testYml: {composeFile},
	}

	err = Check(logger, filesByExtension)
	require.NoError(t, err, "lint should pass with valid Docker secrets pattern")
}

func TestLintDockerSecrets_InlinePassword(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		content     string
		wantErr     bool
		errContains string
	}{
		{
			name: "inline POSTGRES_PASSWORD",
			content: `version: '3.8'
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: mysecretpassword
`,
			wantErr:     true,
			errContains: testInlineCredentialViolations,
		},
		{
			name: "inline POSTGRES_USER",
			content: `version: '3.8'
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_USER: admin
`,
			wantErr:     true,
			errContains: testInlineCredentialViolations,
		},
		{
			name: "inline DATABASE_URL",
			content: `version: '3.8'
services:
  app:
    image: myapp:latest
    environment:
      DATABASE_URL: postgres://user:pass@localhost:5432/db
`,
			wantErr:     true,
			errContains: testInlineCredentialViolations,
		},
		{
			name: "inline API_KEY",
			content: `version: '3.8'
services:
  app:
    image: myapp:latest
    environment:
      API_KEY: sk-1234567890
`,
			wantErr:     true,
			errContains: testInlineCredentialViolations,
		},
		{
			name: "inline SECRET_KEY",
			content: `version: '3.8'
services:
  app:
    image: myapp:latest
    environment:
      SECRET_KEY: my-secret-key-value
`,
			wantErr:     true,
			errContains: testInlineCredentialViolations,
		},
		{
			name: "valid _FILE pattern",
			content: `version: '3.8'
services:
  db:
    image: postgres:16
    secrets:
      - postgres_password
    environment:
      POSTGRES_PASSWORD_FILE: /run/secrets/postgres_password

secrets:
  postgres_password:
    file: ./secrets/postgres_password.secret
`,
			wantErr: false,
		},
		{
			name: "valid file:// URI pattern",
			content: `version: '3.8'
services:
  app:
    image: myapp:latest
    secrets:
      - db_url
    command:
      - --database-url=file:///run/secrets/db_url

secrets:
  db_url:
    file: ./secrets/db_url.secret
`,
			wantErr: false,
		},
		{
			name: "commented out credential",
			content: `version: '3.8'
services:
  db:
    image: postgres:16
    environment:
      # POSTGRES_PASSWORD: old_password
      POSTGRES_PASSWORD_FILE: /run/secrets/postgres_password
`,
			wantErr: false,
		},
		{
			name: "non-environment credential reference",
			content: `version: '3.8'
services:
  app:
    image: myapp:latest
    ports:
      - "8080:8080"
`,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tempDir := t.TempDir()
			composeFile := filepath.Join(tempDir, cryptoutilSharedMagic.DOCKER_COMPOSE_YML)

			err := os.WriteFile(composeFile, []byte(tt.content), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			logger := cryptoutilCmdCicdCommon.NewLogger("test")
			filesByExtension := map[string][]string{
				testYml: {composeFile},
			}

			err = Check(logger, filesByExtension)

			if tt.wantErr {
				require.Error(t, err, "lint should fail for inline credentials")
				require.Contains(t, err.Error(), tt.errContains)
			} else {
				require.NoError(t, err, "lint should pass for valid Docker secrets pattern")
			}
		})
	}
}

func TestCheckComposeFileSecrets_NonExistentFile(t *testing.T) {
	t.Parallel()

	violations, err := CheckComposeFileSecrets("/nonexistent/file.yml")
	require.Error(t, err, "should fail for non-existent file")
	require.Nil(t, violations)
}

func TestCheckComposeFileSecrets_MultipleViolations(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	composeFile := filepath.Join(tempDir, cryptoutilSharedMagic.DOCKER_COMPOSE_YML)

	content := `version: '3.8'
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_USER: admin
      POSTGRES_PASSWORD: secretpass
      POSTGRES_DB: mydb
`
	err := os.WriteFile(composeFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	violations, err := CheckComposeFileSecrets(composeFile)
	require.NoError(t, err)
	require.Len(t, violations, 3, "should detect 3 inline credentials")
	require.Equal(t, "POSTGRES_PASSWORD: [REDACTED]", violations[1].Content)
	require.NotContains(t, violations[1].Content, "secretpass")
}

func TestCheckComposeFileSecrets_MixedValidInvalid(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	composeFile := filepath.Join(tempDir, cryptoutilSharedMagic.DOCKER_COMPOSE_YML)

	content := `version: '3.8'
services:
  db:
    image: postgres:16
    secrets:
      - postgres_password
    environment:
      POSTGRES_PASSWORD_FILE: /run/secrets/postgres_password
      POSTGRES_USER: admin

secrets:
  postgres_password:
    file: ./secrets/postgres_password.secret
`
	err := os.WriteFile(composeFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	violations, err := CheckComposeFileSecrets(composeFile)
	require.NoError(t, err)
	require.Len(t, violations, 1, "should detect 1 inline credential (POSTGRES_USER)")
}

func TestCheck_FailedToOpenComposeFile(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := cryptoutilCmdCicdCommon.NewQuietLoggerWithWriter("test", &output)

	filesByExtension := map[string][]string{
		testYml: {"/nonexistent/path/compose.yml"},
	}

	err := Check(logger, filesByExtension)
	require.ErrorContains(t, err, "/nonexistent/path/compose.yml")
	require.Contains(t, output.String(), "/nonexistent/path/compose.yml")
}

func TestCheckComposeFileSecrets_EnvironmentSectionExit(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	composeFile := filepath.Join(tmpDir, cryptoutilSharedMagic.COMPOSE_YML)

	// Compose file where environment section is followed by a top-level key.
	// This triggers the inEnvironmentSection = false branch when seeing networks:.
	content := `services:
  myapp:
    image: alpine:latest
    environment:
      - POSTGRES_PASSWORD_FILE=/run/secrets/pg_pass.secret
networks:
  default:
    driver: bridge
`
	require.NoError(t, os.WriteFile(composeFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions))

	violations, err := CheckComposeFileSecrets(composeFile)
	require.NoError(t, err)
	require.Empty(t, violations)
}

func TestCheckComposeFileSecrets_EnvironmentSectionExitNonKeyLine(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	composeFile := filepath.Join(tmpDir, cryptoutilSharedMagic.COMPOSE_YML)

	// Environment section followed by a continuation line that is not a key, comment, or list.
	content := `services:
  myapp:
    image: alpine:latest
    environment:
      - SAFE_VAR=safe
    NOTAKEY
`
	require.NoError(t, os.WriteFile(composeFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions))

	violations, err := CheckComposeFileSecrets(composeFile)
	require.NoError(t, err)
	require.Empty(t, violations)
}

func TestCheckComposeFileSecrets_ScannerError(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	composeFile := filepath.Join(tmpDir, cryptoutilSharedMagic.COMPOSE_YML)

	// Create a file with a line exceeding bufio.MaxScanTokenSize to trigger scanner.Err().
	longLine := "services:\n  myapp:\n    environment:\n      - " + strings.Repeat("x", 70000) + "\n"
	require.NoError(t, os.WriteFile(composeFile, []byte(longLine), cryptoutilSharedMagic.CacheFilePermissions))

	_, err := CheckComposeFileSecrets(composeFile)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to read file")
}
