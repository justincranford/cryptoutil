package lint_deployments

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"gopkg.in/yaml.v3"
)

// SecretValidationResult holds results of secret validation.
type SecretValidationResult struct {
	Valid    bool
	Errors   []string
	Warnings []string
}

// secretKeyPatterns are field name substrings that indicate credential fields.
var secretKeyPatterns = []string{
	valuePassword, valuePasswd, "secret", cryptoutilSharedMagic.ParamToken, valueAPIKey,
	valueAPIKeyValue2E9BC6C9, valuePrivateKey, valuePrivateKeyValue189759FA, valuePepper,
}

// minSecretLengthRaw is the minimum acceptable length in bytes for raw secret files.
// Decision 15:E per quizme-v3 Q3.
const minSecretLengthRaw = 32

// secretFilePatterns are substrings in secret file names that indicate high-entropy credential content.
var secretFilePatterns = []string{
	valuePassword, valuePasswd, valuePepper, valuePrivateKeyValue189759FA, valuePrivateKey,
	valueAPIKeyValue2E9BC6C9, valueAPIKey, "secret_key", "secret-key",
	"unseal", "hash_pepper", "hash-pepper",
}

// safeConfigPrefixes are prefixes for config values that indicate safe external references.
var safeConfigPrefixes = []string{
	"file:///run/secrets/",
	cryptoutilSharedMagic.FileURIScheme,
	"sqlite://",
	cryptoutilSharedMagic.SQLiteMemoryPlaceholder,
}

// ValidateSecrets validates secret files and checks for inline secrets in configs.
func ValidateSecrets(deploymentPath string) (*SecretValidationResult, error) {
	result := &SecretValidationResult{Valid: true}

	info, statErr := os.Stat(deploymentPath)
	if statErr != nil {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("[ValidateSecrets] path not found: %s", deploymentPath))

		return result, nil //nolint:nilerr // Error aggregation pattern: validation errors collected in result.Errors, nil Go error allows validator pipeline to continue.
	}

	if !info.IsDir() {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("[ValidateSecrets] path is not a directory: %s", deploymentPath))

		return result, nil
	}

	secretsDir := filepath.Join(deploymentPath, validatorNameSecrets)

	if dirInfo, err := os.Stat(secretsDir); err == nil {
		if dirInfo.IsDir() {
			validateSecretFileLengths(secretsDir, result)
		} else {
			addSecretValidationError(result, fmt.Sprintf("secrets path is not a directory: %s", secretsDir))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addSecretValidationError(result, fmt.Sprintf("cannot inspect secrets directory: %s: %v", secretsDir, err))
	}

	configsDir := filepath.Join(deploymentPath, cryptoutilSharedMagic.CICDConfigsDir)

	if dirInfo, err := os.Stat(configsDir); err == nil {
		if dirInfo.IsDir() {
			validateConfigInlineSecrets(configsDir, result)
		} else {
			addSecretValidationError(result, fmt.Sprintf("configs path is not a directory: %s", configsDir))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addSecretValidationError(result, fmt.Sprintf("cannot inspect configs directory: %s: %v", configsDir, err))
	}

	composePath, err := findComposeFile(deploymentPath)
	if err != nil {
		addSecretValidationError(result, err.Error())
	}

	if composePath != "" {
		validateComposeInlineSecrets(composePath, result)
	}

	return result, nil
}

func addSecretValidationError(result *SecretValidationResult, message string) {
	result.Valid = false
	result.Errors = append(result.Errors, message)
}

// validateSecretFileLengths checks that secret files meet minimum length requirements.
func validateSecretFileLengths(secretsDir string, result *SecretValidationResult) {
	validateSecretFileLengthsWithReadFile(secretsDir, result, os.ReadFile)
}

func validateSecretFileLengthsWithReadFile(
	secretsDir string,
	result *SecretValidationResult,
	readFileFn func(string) ([]byte, error),
) {
	entries, err := os.ReadDir(secretsDir)
	if err != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot read secrets directory: %s: %v", secretsDir, err))

		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if !isSecretFile(name) {
			continue
		}

		filePath := filepath.Join(secretsDir, name)

		content, readErr := readFileFn(filePath)
		if readErr != nil {
			addSecretValidationError(result, fmt.Sprintf("cannot read secret file: %s: %v", name, readErr))

			continue
		}

		trimmed := strings.TrimSpace(string(content))

		if !isHighEntropySecretFile(name) {
			continue
		}

		checkSecretLength(name, trimmed, result)
	}
}

// isSecretFile returns true if the filename indicates a secret file.
func isSecretFile(name string) bool {
	return strings.HasSuffix(name, cryptoutilSharedMagic.CICDTemplateSecretFileSuffix) || strings.HasSuffix(name, cryptoutilSharedMagic.CICDTemplateSecretFileNeverSuffix)
}

// isHighEntropySecretFile returns true if the secret file name indicates it should contain
// high-entropy content (passwords, peppers, keys) rather than identifiers (usernames, database names).
func isHighEntropySecretFile(name string) bool {
	lower := strings.ToLower(name)

	for _, pattern := range secretFilePatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}

	return false
}

// checkSecretLength validates that a secret value meets minimum length requirements.
func checkSecretLength(name string, value string, result *SecretValidationResult) {
	rawLen := len(value)
	if rawLen == 0 {
		result.Valid = false
		result.Errors = append(result.Errors,
			fmt.Sprintf("[ValidateSecrets] secret file '%s' is empty | Fix: add content to secret file | See: ENG-HANDBOOK.md Section 13.3", name))

		return
	}

	if rawLen >= minSecretLengthRaw {
		return
	}

	result.Warnings = append(result.Warnings,
		fmt.Sprintf("secret file '%s' has %d bytes (minimum recommended: %d)",
			name, rawLen, minSecretLengthRaw))
}

// validateConfigInlineSecrets checks config files for inline credential values.
func validateConfigInlineSecrets(configsDir string, result *SecretValidationResult) {
	entries, err := os.ReadDir(configsDir)
	if err != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot read configs directory: %s: %v", configsDir, err))

		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if !isYAMLFile(entry.Name()) {
			continue
		}

		filePath := filepath.Join(configsDir, entry.Name())
		checkConfigFileForInlineSecrets(filePath, entry.Name(), result)
	}
}

// checkConfigFileForInlineSecrets reads a config file and checks for inline credential values.
func checkConfigFileForInlineSecrets(filePath string, fileName string, result *SecretValidationResult) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot read config file: %s: %v", fileName, err))

		return
	}

	var config map[string]any
	if yamlErr := yaml.Unmarshal(data, &config); yamlErr != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot parse config file: %s", fileName))

		return
	}

	scanConfigMapForSecrets(config, fileName, "", result)
}

// scanConfigMapForSecrets recursively scans a config map for inline credential values.
func scanConfigMapForSecrets(config map[string]any, fileName string, prefix string, result *SecretValidationResult) {
	for key, val := range config {
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}

		scanConfigSecretValue(key, val, fileName, fullKey, result)
	}
}

func scanConfigSecretValue(key string, value any, fileName, path string, result *SecretValidationResult) {
	switch typed := value.(type) {
	case map[string]any:
		scanConfigMapForSecrets(typed, fileName, path, result)
	case []any:
		for index, item := range typed {
			scanConfigSecretValue(key, item, fileName, fmt.Sprintf("%s[%d]", path, index), result)
		}
	case string:
		if isSecretFieldName(key) && typed != "" && !isSafeReference(typed) {
			addInlineConfigSecretError(result, fileName, path)
		}
	}
}

func addInlineConfigSecretError(result *SecretValidationResult, fileName, key string) {
	addSecretValidationError(result, fmt.Sprintf("[ValidateSecrets] config '%s': field '%s' contains inline secret | Fix: use 'file:///run/secrets/' reference or move to external vault | See: ENG-HANDBOOK.md Section 13.3", fileName, key))
}

// isSecretFieldName returns true if the field name matches known credential patterns.
func isSecretFieldName(name string) bool {
	lower := strings.ToLower(name)

	for _, pattern := range secretKeyPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}

	return false
}

// isSafeReference returns true if the value uses a safe external reference pattern.
func isSafeReference(value string) bool {
	for _, prefix := range safeConfigPrefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}

	return false
}

// findComposeFile locates the compose file in a deployment directory.
func findComposeFile(deploymentPath string) (string, error) {
	candidates := []string{cryptoutilSharedMagic.COMPOSE_YML, cryptoutilSharedMagic.COMPOSE_YAML, cryptoutilSharedMagic.DOCKER_COMPOSE_YML}

	for _, name := range candidates {
		path := filepath.Join(deploymentPath, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("cannot inspect compose file %s: %w", path, err)
		}
	}

	return "", nil
}

// validateComposeInlineSecrets checks compose environment variables for inline credential values.
func validateComposeInlineSecrets(composePath string, result *SecretValidationResult) {
	data, err := os.ReadFile(composePath)
	if err != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot read compose file: %s: %v", filepath.Base(composePath), err))

		return
	}

	var compose composeFile
	if yamlErr := yaml.Unmarshal(data, &compose); yamlErr != nil {
		addSecretValidationError(result, fmt.Sprintf("cannot parse compose file: %s", filepath.Base(composePath)))

		return
	}

	fileName := filepath.Base(composePath)

	for svcName, svc := range compose.Services {
		checkServiceEnvForInlineSecrets(svcName, extractEnvironmentVars(&svc), fileName, result)
	}
}

// checkServiceEnvForInlineSecrets checks a service's environment variables for inline secrets.
func checkServiceEnvForInlineSecrets(svcName string, env map[string]string, fileName string, result *SecretValidationResult) {
	for key, strVal := range env {
		if !isSecretFieldName(key) {
			continue
		}

		if isSafeReference(strVal) {
			continue
		}

		if strings.HasPrefix(strVal, "/run/secrets/") {
			continue
		}

		if strVal == "" {
			continue
		}

		result.Valid = false
		result.Errors = append(result.Errors,
			fmt.Sprintf("[ValidateSecrets] compose '%s': service '%s' env '%s' contains inline secret | Fix: use Docker secrets with _FILE suffix | See: ENG-HANDBOOK.md Section 13.3", fileName, svcName, key))
	}
}

// FormatSecretValidationResult formats a SecretValidationResult for display.
func FormatSecretValidationResult(result *SecretValidationResult) string {
	if result == nil {
		return "Secret Validation: SKIP (no result)"
	}

	var sb strings.Builder

	status := statusPass
	if !result.Valid {
		status = statusFail
	}

	fmt.Fprintf(&sb, "Secret Validation: %s\n", status)

	for _, e := range result.Errors {
		fmt.Fprintf(&sb, "  ERROR: %s\n", e)
	}

	for _, w := range result.Warnings {
		fmt.Fprintf(&sb, "  WARN: %s\n", w)
	}

	return sb.String()
}
