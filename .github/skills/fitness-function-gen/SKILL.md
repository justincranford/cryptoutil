---
name: fitness-function-gen
description: "Generate a new architecture fitness function (linter) for the cryptoutil lint-fitness framework. Use when adding a new architectural invariant that should be enforced via go run ./cmd/cicd-lint lint-fitness across every service."
argument-hint: "[linter-name] [architectural rule description]"
---

Generate a new architecture fitness function for the cryptoutil lint-fitness framework.

## Purpose

Use this skill when an architectural rule from `docs/ENG-HANDBOOK.md` must be enforced by `go run ./cmd/cicd-lint lint-fitness` rather than by review alone.

- Adding a new architectural rule from ENG-HANDBOOK.md that must be enforced programmatically
- Migrating a soft architectural guideline to a hard enforced check
- Extending compliance checking for a new pattern (e.g., new file naming conventions)

Use `psid-template-sync` instead when the change is only a template-instantiation update and does not require a new linter.

## Key Rules

- MUST return hard error (`fmt.Errorf`) on absent required directories (never `return nil`)
- Prefer `fs.FS`, `io.Reader`, or explicit function parameters for filesystem and input seams so error paths are unit-testable
- Validator error aggregation: collect ALL violations before returning (never short-circuit)

## Fitness Function Registration

Every fitness function MUST:
1. Live in `internal/apps-tools/cicd_lint/lint_fitness/<snake_case_directory>/`; use a kebab-case CLI name.
2. Export a Check(logger *cryptoutilCmdCicdCommon.Logger) error function
3. Be registered in both `lint_fitness.go` and `lint-fitness-registry.yaml`.
4. Achieve ≥98% test coverage (infrastructure/utility target).

## Directory Structure

```text
internal/apps-tools/cicd_lint/lint_fitness/
+-- lint_fitness.go
+-- your_linter_name/
    +-- your_linter_name.go
    +-- your_linter_name_test.go
```

## Implementation Template

```go
// Package your_linter_name enforces ENG-HANDBOOK.md Section X.Y.
package your_linter_name

import (
    "fmt"
    "os"
    "path/filepath"

    cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
)

func Check(logger *cryptoutilCmdCicdCommon.Logger) error {
    return CheckInDir(logger, ".", filepath.Walk, os.Open)
}

func CheckInDir(
    logger *cryptoutilCmdCicdCommon.Logger,
    rootDir string,
    walkFn func(string, filepath.WalkFunc) error,
    openFn func(string) (*os.File, error),
) error {
    logger.Log("Checking [rule]...")

    var violations []string

    // Walk and open files through the injected functions; collect violations.

    if len(violations) > 0 {
        for _, violation := range violations {
            logger.Log(fmt.Sprintf("VIOLATION: %s", violation))
        }

        return fmt.Errorf("[rule] check found %d violation(s)", len(violations))
    }

    logger.Log("[rule] check passed")

    return nil
}
```

## Registration

Register the kebab-case CLI name and linter function in
`internal/apps-tools/cicd_lint/lint_fitness/lint_fitness.go`. Also add the
matching name, snake_case package directory, description, and category to
`internal/apps-tools/cicd_lint/lint_fitness/lint-fitness-registry.yaml`.

```go
import (
    // ... existing imports
    lintFitnessYourLinter "cryptoutil/internal/apps-tools/cicd_lint/lint_fitness/your_linter_name"
)

var registeredLinters = []struct { name string; linter LinterFunc }{
    // ... existing linters
    {"your-linter-name", lintFitnessYourLinter.Check}, // Add here
}
```

```yaml
- name: your-linter-name
  directory: your_linter_name
  description: One-sentence description of the check.
  category: architecture
```

## Test Template

```go
package your_linter_name

import (
    "os"
    "path/filepath"
    "testing"

    cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
    cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
    "github.com/stretchr/testify/require"
)

func newTestLogger() *cryptoutilCmdCicdCommon.Logger {
    return cryptoutilCmdCicdCommon.NewLogger("test")
}

func TestCheckInDir_CompliantFile_Passes(t *testing.T) {
    t.Parallel()

    tmp := t.TempDir()
    require.NoError(t, os.WriteFile(
        filepath.Join(tmp, "compliant.go"),
        []byte("package foo\n// compliant content\n"),
        cryptoutilSharedMagic.FilePermissionsDefault,
    ))

    require.NoError(t, CheckInDir(newTestLogger(), tmp, filepath.Walk, os.Open))
}

func TestCheckInDir_ViolatingFile_Fails(t *testing.T) {
    t.Parallel()

    tmp := t.TempDir()
    require.NoError(t, os.WriteFile(
        filepath.Join(tmp, "violating.go"),
        []byte("package foo\n// violating content\n"),
        cryptoutilSharedMagic.FilePermissionsDefault,
    ))

    err := CheckInDir(newTestLogger(), tmp, filepath.Walk, os.Open)
    require.Error(t, err)
    require.Contains(t, err.Error(), "violation")
}

func TestCheck_RealWorkspace_Passes(t *testing.T) {
    t.Parallel()

    require.NoError(t, Check(newTestLogger()))
}
```

For checks that apply uniformly to every product-service, iterate
`registry.AllProductServices()` rather than hardcoding PS-IDs. Use the registry's
`PSID`, `DisplayName`, `InternalAppsDir`, and `MagicFile` fields as applicable.

**Real-workspace test is mandatory**: Add `TestCheck_RealWorkspace` against the actual workspace. It reveals existing violations before the checker is committed, so fix those violations in the same change.

## Critical Notes

- **CheckInDir pattern**: Separate Check from parameterized CheckInDir. Inject file traversal and reading functions so error paths are testable.
- **Error aggregation**: NEVER short-circuit. Collect ALL violations before returning. Report them all, then return one consolidated error.
- **File permissions**: Use `cryptoutilSharedMagic.FilePermissionsDefault` for test files (0o600). Use `cryptoutilSharedMagic.FilePermOwnerReadWriteExecuteGroupOtherReadExecute` for directories (0o755). Never use raw octal literals — the `magic-usage` linter enforces this.
- **t.Parallel()**: MANDATORY on all tests EXCEPT those using os.Chdir. Add // Sequential: comment for those.

## After Creation

1. Run `go run ./cmd/cicd-lint lint-fitness` and require it to pass with the new linter registered.
2. Run `go test ./internal/apps-tools/cicd_lint/lint_fitness/...` and keep coverage at or above 98% for the touched package set.
3. Commit with `ci(cicd): add [linter-name] fitness function`.

Use `// Sequential:` for tests that mutate process-wide state and cannot run in parallel.
