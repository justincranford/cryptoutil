// Copyright (c) 2025-2026 Justin Cranford.
package lint_go_mod

import (
	"fmt"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	lintGoModOutdatedDeps "cryptoutil/internal/apps-tools/cicd_lint/lint_go_mod/outdated_deps"
)

// LinterFunc is a function type for individual go.mod linters.
// Each linter receives a logger, returning an error if issues are found.
type LinterFunc func(logger *cryptoutilCmdCicdCommon.Logger) error

type linterInDirFunc func(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error

// registeredLinters holds all linters to run as part of lint-go-mod.
var registeredLinters = []struct {
	name        string
	linter      LinterFunc
	linterInDir linterInDirFunc
}{
	{"outdated-deps", lintGoModOutdatedDeps.Check, lintGoModOutdatedDeps.CheckInDir},
}

// Lint runs all registered go.mod linters.
// Returns an error if any linter finds issues.
func Lint(logger *cryptoutilCmdCicdCommon.Logger) error {
	return LintInDir(logger, ".")
}

// LintInDir runs all registered go.mod linters under rootDir.
func LintInDir(logger *cryptoutilCmdCicdCommon.Logger, rootDir string) error {
	logger.Log("Running go.mod linters...")

	var errors []error

	for _, l := range registeredLinters {
		logger.Log(fmt.Sprintf("Running linter: %s", l.name))

		var err error
		if l.linterInDir != nil {
			err = l.linterInDir(logger, rootDir)
		} else {
			err = l.linter(logger)
		}

		if err != nil {
			errors = append(errors, fmt.Errorf("%s: %w", l.name, err))
		}
	}

	if len(errors) > 0 {
		logger.Log(fmt.Sprintf("lint-go-mod completed with %d errors", len(errors)))

		return fmt.Errorf("lint-go-mod failed with %d errors", len(errors))
	}

	logger.Log("lint-go-mod completed successfully")

	return nil
}
