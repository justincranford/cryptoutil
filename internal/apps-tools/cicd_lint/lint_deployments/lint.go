// Copyright (c) 2025-2026 Justin Cranford.
package lint_deployments

import (
	"fmt"
	"path/filepath"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

// Lint runs all 8 deployment validators sequentially with aggregated error reporting.
// Uses the default deployments/ and configs/ directories.
// Returns an error if any validator fails.
func Lint(logger *cryptoutilCmdCicdCommon.Logger) error {
	return LintInDir(logger, ".")
}

// LintInDir runs all deployment validators using deployment and config paths rooted in rootDir.
func LintInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	deploymentsDir := filepath.Join(rootDir, defaultDeploymentsDir)
	configsDir := filepath.Join(rootDir, cryptoutilSharedMagic.CICDConfigsDir)
	logger.Log(fmt.Sprintf("Validating deployments dir=%s configs dir=%s", deploymentsDir, configsDir))

	result := ValidateAll(deploymentsDir, configsDir)

	logger.Log(FormatAllValidationResult(result))

	if !result.AllPassed() {
		if logger.IsQuiet() {
			for _, validation := range result.Results {
				if validation.Name == validatorNameSecrets && !validation.Passed {
					logger.LogError(fmt.Errorf("%s (%s): %s", validation.Name, validation.Target, validation.Output))
				}
			}
		}

		return fmt.Errorf("lint-deployments failed: %d of %d validators failed (duration: %s)",
			countFailed(result), len(result.Results), result.TotalDuration)
	}

	logger.Log(fmt.Sprintf("  \u2705 All %d validators passed (duration: %s)", len(result.Results), result.TotalDuration))

	return nil
}

// countFailed returns the number of validators that did not pass.
func countFailed(result *AllValidationResult) int {
	count := 0

	for i := range result.Results {
		if !result.Results[i].Passed {
			count++
		}
	}

	return count
}
