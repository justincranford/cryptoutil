package lint_deployments_test

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"

	. "cryptoutil/internal/apps-tools/cicd_lint/lint_deployments"
)

// createRequiredSecrets creates all 14 required secret files in the secrets directory.
func createRequiredSecrets(t *testing.T, baseDir string) {
	t.Helper()

	secretsPath := filepath.Join(baseDir, testSecrets)
	requiredSecrets := []string{
		testUnseal1of5Secret, testUnseal2of5Secret, testUnseal3of5Secret,
		testUnseal4of5Secret, testUnseal5of5Secret, "hash_pepper_v3.secret",
		testPostgresURLSecret, testPostgresUsernameSecret,
		testPostgresPasswordSecret, testPostgresDatabaseSecret,
		"browser_username.secret", "browser_password.secret",
		"service_username.secret", "service_password.secret",
	}

	for _, secret := range requiredSecrets {
		require.NoError(t, os.WriteFile(filepath.Join(secretsPath, secret), []byte("secret-value"), cryptoutilSharedMagic.CacheFilePermissions))
	}
}

// createRequiredConfigFiles creates the 5 required framework config files for a PRODUCT-SERVICE.
func createRequiredConfigFiles(t *testing.T, baseDir string, productService string) {
	t.Helper()

	configPath := filepath.Join(baseDir, testConfig)
	requiredConfigs := []string{
		productService + "-app-framework-common.yml",
		productService + "-app-framework-sqlite-1.yml",
		productService + "-app-framework-sqlite-2.yml",
		productService + "-app-framework-postgresql-1.yml",
		productService + "-app-framework-postgresql-2.yml",
		productService + "-app-domain-common.yml",
		productService + "-app-domain-sqlite-1.yml",
		productService + "-app-domain-sqlite-2.yml",
		productService + "-app-domain-postgresql-1.yml",
		productService + "-app-domain-postgresql-2.yml",
	}

	for _, cfg := range requiredConfigs {
		require.NoError(t, os.WriteFile(filepath.Join(configPath, cfg), []byte("# config"), cryptoutilSharedMagic.CacheFilePermissions))
	}
}

// createValidProductServiceDeployment creates a fully valid PRODUCT-SERVICE deployment directory.
func createValidProductServiceDeployment(t *testing.T, baseDir string, productService string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testConfig), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
	require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
	require.NoError(t, os.WriteFile(filepath.Join(baseDir, testDockerfile), []byte("FROM alpine"), cryptoutilSharedMagic.CacheFilePermissions))

	createRequiredSecrets(t, baseDir)
	createRequiredConfigFiles(t, baseDir, productService)
}

func TestValidateDeploymentStructure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		deploymentName     string
		structType         string
		setupFunc          func(t *testing.T, baseDir string)
		wantValid          bool
		wantMissingDirs    []string
		wantMissingFiles   []string
		wantMissingSecrets []string
		wantErrors         []string
	}{
		{
			name:           "valid PRODUCT-SERVICE deployment",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				createValidProductServiceDeployment(t, baseDir, cryptoutilSharedMagic.OTLPServiceSMKMS)
			},
			wantValid: true,
		},
		{
			name:           "valid PRODUCT-SERVICE deployment with optional demo and e2e",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				createValidProductServiceDeployment(t, baseDir, cryptoutilSharedMagic.OTLPServiceSMKMS)
				// Add optional demo and e2e files (should not cause errors).
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testConfig, "sm-kms-demo.yml"), []byte("# demo"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testConfig, "sm-kms-e2e.yml"), []byte("# e2e"), cryptoutilSharedMagic.CacheFilePermissions))
			},
			wantValid: true,
		},
		{
			name:           "valid PRODUCT-SERVICE deployment with identity-authz multi-part name",
			deploymentName: cryptoutilSharedMagic.OTLPServiceIdentityAuthz,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				createValidProductServiceDeployment(t, baseDir, cryptoutilSharedMagic.OTLPServiceIdentityAuthz)
			},
			wantValid: true,
		},
		{
			name:           "missing secrets directory",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testConfig), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testDockerfile), []byte("FROM alpine"), cryptoutilSharedMagic.CacheFilePermissions))
			},
			wantValid:       false,
			wantMissingDirs: []string{testSecrets},
		},
		{
			name:           "missing config directory",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testDockerfile), []byte("FROM alpine"), cryptoutilSharedMagic.CacheFilePermissions))
				createRequiredSecrets(t, baseDir)
			},
			wantValid:       false,
			wantMissingDirs: []string{testConfig},
		},
		{
			name:           "missing compose.yml",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testConfig), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testDockerfile), []byte("FROM alpine"), cryptoutilSharedMagic.CacheFilePermissions))
				createRequiredSecrets(t, baseDir)
				createRequiredConfigFiles(t, baseDir, cryptoutilSharedMagic.OTLPServiceSMKMS)
			},
			wantValid:        false,
			wantMissingFiles: []string{cryptoutilSharedMagic.COMPOSE_YML},
		},
		{
			name:           "missing Dockerfile",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testConfig), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				createRequiredSecrets(t, baseDir)
				createRequiredConfigFiles(t, baseDir, cryptoutilSharedMagic.OTLPServiceSMKMS)
			},
			wantValid:        false,
			wantMissingFiles: []string{testDockerfile},
		},
		{
			name:           "missing some secrets",
			deploymentName: cryptoutilSharedMagic.OTLPServiceSMKMS,
			structType:     testProductService,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testConfig), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testDockerfile), []byte("FROM alpine"), cryptoutilSharedMagic.CacheFilePermissions))
				// Only create 2 of 10 required secrets.
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testSecrets, testUnseal1of5Secret), []byte("s"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, testSecrets, "hash_pepper_v3.secret"), []byte("s"), cryptoutilSharedMagic.CacheFilePermissions))
				createRequiredConfigFiles(t, baseDir, cryptoutilSharedMagic.OTLPServiceSMKMS)
			},
			wantValid: false,
			wantMissingSecrets: []string{
				testUnseal2of5Secret, testUnseal3of5Secret,
				testUnseal4of5Secret, testUnseal5of5Secret,
				testPostgresURLSecret, testPostgresUsernameSecret,
				testPostgresPasswordSecret, testPostgresDatabaseSecret,
			},
		},
		{
			name:           "valid template deployment",
			deploymentName: cryptoutilSharedMagic.SkeletonTemplateServiceName,
			structType:     cryptoutilSharedMagic.SkeletonTemplateServiceName,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.MkdirAll(filepath.Join(baseDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				createRequiredSecrets(t, baseDir)
			},
			wantValid: true,
		},
		{
			name:           "valid infrastructure deployment",
			deploymentName: cryptoutilSharedMagic.DockerServiceGrafanaOtelLgtm,
			structType:     testInfrastructure,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
			},
			wantValid: true,
		},
		{
			name:           "infrastructure with optional files",
			deploymentName: cryptoutilSharedMagic.DockerServiceGrafanaOtelLgtm,
			structType:     testInfrastructure,
			setupFunc: func(t *testing.T, baseDir string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("version: '3'"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, "init-db.sql"), []byte("CREATE TABLE test;"), cryptoutilSharedMagic.CacheFilePermissions))
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, "README.md"), []byte("# README"), cryptoutilSharedMagic.CacheFilePermissions))
			},
			wantValid: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			tc.setupFunc(t, tmpDir)

			result := ValidateDeploymentStructure(tmpDir, tc.deploymentName, tc.structType)

			require.Equal(t, tc.wantValid, result.Valid, "validity mismatch")
			require.ElementsMatch(t, tc.wantMissingDirs, result.MissingDirs, "missing dirs mismatch")
			require.ElementsMatch(t, tc.wantMissingFiles, result.MissingFiles, "missing files mismatch")
			require.ElementsMatch(t, tc.wantMissingSecrets, result.MissingSecrets, "missing secrets mismatch")
		})
	}
}

func TestValidateDeploymentStructure_UnknownType(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	require.Panics(t, func() {
		ValidateDeploymentStructure(tmpDir, "test", "UNKNOWN-TYPE")
	}, "should panic for unknown structure type")
}

// TestValidateAllDeployments_ProductAndSuiteAndTemplate tests PRODUCT, SUITE, template paths.
func TestValidateAllDeployments_ProductAndSuiteAndTemplate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setup     func(t *testing.T) string
		wantCount int
	}{
		{
			name: "product directory triggers PRODUCT validation",
			setup: func(t *testing.T) string {
				t.Helper()

				tmpDir := t.TempDir()
				productDir := filepath.Join(tmpDir, cryptoutilSharedMagic.IdentityProductName)
				require.NoError(t, os.MkdirAll(filepath.Join(productDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
				require.NoError(t, os.WriteFile(
					filepath.Join(productDir, cryptoutilSharedMagic.COMPOSE_YML),
					[]byte("name: identity\n"), cryptoutilSharedMagic.CacheFilePermissions))

				return tmpDir
			},
			wantCount: 1,
		},
		{
			name: "suite directory triggers SUITE validation",
			setup: func(t *testing.T) string {
				t.Helper()

				tmpDir := t.TempDir()
				suiteDir := filepath.Join(tmpDir, cryptoutilSharedMagic.DefaultOTLPServiceDefault)
				require.NoError(t, os.MkdirAll(filepath.Join(suiteDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
				require.NoError(t, os.WriteFile(
					filepath.Join(suiteDir, cryptoutilSharedMagic.COMPOSE_YML),
					[]byte("name: "+cryptoutilSharedMagic.DefaultOTLPServiceDefault+"\n"), cryptoutilSharedMagic.CacheFilePermissions))

				return tmpDir
			},
			wantCount: 1,
		},
		{
			name: "template directory triggers template validation",
			setup: func(t *testing.T) string {
				t.Helper()

				tmpDir := t.TempDir()
				templateDir := filepath.Join(tmpDir, cryptoutilSharedMagic.SkeletonTemplateServiceName)
				require.NoError(t, os.MkdirAll(filepath.Join(templateDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
				require.NoError(t, os.WriteFile(
					filepath.Join(templateDir, cryptoutilSharedMagic.COMPOSE_YML),
					[]byte("name: template\n"), cryptoutilSharedMagic.CacheFilePermissions))

				return tmpDir
			},
			wantCount: 1,
		},
		{
			name: "empty root returns no results",
			setup: func(t *testing.T) string {
				t.Helper()

				return t.TempDir()
			},
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := tc.setup(t)
			results, err := ValidateAllDeployments(root)
			require.NoError(t, err)
			require.Len(t, results, tc.wantCount)
		})
	}
}

// TestValidateDeploymentStructure_ProductType tests PRODUCT type triggers product secrets.
func TestValidateDeploymentStructure_ProductType(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("n: t\n"), cryptoutilSharedMagic.CacheFilePermissions))

	result := ValidateDeploymentStructure(tmpDir, cryptoutilSharedMagic.IdentityProductName, "PRODUCT")
	require.NotNil(t, result)

	// Missing product secrets should cause invalid.
	require.False(t, result.Valid)
}

// TestValidateDeploymentStructure_SuiteType tests SUITE type triggers suite secrets.
func TestValidateDeploymentStructure_SuiteType(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, testSecrets), cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, cryptoutilSharedMagic.COMPOSE_YML), []byte("n: t\n"), cryptoutilSharedMagic.CacheFilePermissions))

	result := ValidateDeploymentStructure(tmpDir, cryptoutilSharedMagic.DefaultOTLPServiceDefault, "SUITE")
	require.NotNil(t, result)

	// Missing suite secrets should cause invalid.
	require.False(t, result.Valid)
}

// TestValidateAllDeployments_SharedDatabaseIsolation verifies that when two services share
// identical postgres_database.secret or postgres_username.secret values the DATABASE-ISOLATION
// validator result is present, invalid, and contains a descriptive error.
func TestValidateAllDeployments_SharedDatabaseIsolation(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	// Create two service directories with identical database name and username — this
	// violates the isolation requirement that every service uses a unique database/user.
	for _, svc := range []string{cryptoutilSharedMagic.OTLPServiceSMKMS, cryptoutilSharedMagic.OTLPServiceIdentityAuthz} {
		secretsDir := filepath.Join(tmpDir, svc, testSecrets)
		require.NoError(t, os.MkdirAll(secretsDir, cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupReadExecute))
		require.NoError(t, os.WriteFile(
			filepath.Join(secretsDir, testPostgresDatabaseSecret),
			[]byte("shared_db_name"), cryptoutilSharedMagic.CacheFilePermissions))
		require.NoError(t, os.WriteFile(
			filepath.Join(secretsDir, testPostgresUsernameSecret),
			[]byte("shared_db_user"), cryptoutilSharedMagic.CacheFilePermissions))
	}

	results, err := ValidateAllDeployments(tmpDir)
	require.NoError(t, err)

	// Find the DATABASE-ISOLATION result.
	var dbResult *ValidationResult

	for i := range results {
		if results[i].Type == "DATABASE-ISOLATION" {
			dbResult = &results[i]

			break
		}
	}

	require.NotNil(t, dbResult, "expected DATABASE-ISOLATION result")
	require.False(t, dbResult.Valid)
	// Both the database-name collision and the username collision must be reported.
	require.GreaterOrEqual(t, len(dbResult.Errors), 2)

	for _, diagnostic := range dbResult.Errors {
		require.NotContains(t, diagnostic, "shared_db_name")
		require.NotContains(t, diagnostic, "shared_db_user")
	}
}
