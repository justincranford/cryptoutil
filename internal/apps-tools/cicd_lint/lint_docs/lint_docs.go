// Copyright (c) 2025-2026 Justin Cranford.
// Package lint_docs provides documentation link and encoding validation.
package lint_docs

import (
	"errors"
	"fmt"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilLintArchitectureLinks "cryptoutil/internal/apps-tools/cicd_lint/lint_docs/lint_architecture_links"
	cryptoutilLintDocFileEncoding "cryptoutil/internal/apps-tools/cicd_lint/lint_docs/lint_doc_file_encoding"
)

// LinterFunc is the signature for lint_docs sub-linters.
type LinterFunc func(logger *cryptoutilCmdCicdCommon.Logger) error

// registeredLinters holds the ordered list of documentation linters.
var registeredLinters = []struct {
	name   string
	linter LinterFunc
}{
	{"lint-architecture-links", cryptoutilLintArchitectureLinks.Check},
	{"lint-doc-file-encoding", cryptoutilLintDocFileEncoding.Check},
}

// Lint runs all registered documentation linters sequentially.
// Continues on failure, collecting all errors before returning.
func Lint(logger *cryptoutilCmdCicdCommon.Logger) error {
	var errs []error

	for _, l := range registeredLinters {
		logger.Log(fmt.Sprintf("Running %s", l.name))

		if err := l.linter(logger); err != nil {
			logger.LogError(err)
			errs = append(errs, fmt.Errorf("%s: %w", l.name, err))
		} else {
			logger.Log(fmt.Sprintf("  \u2705 %s passed", l.name))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("lint-docs failed: %w", errors.Join(errs...))
	}

	return nil
}
