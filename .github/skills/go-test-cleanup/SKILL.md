---
name: go-test-cleanup
description: "Diagnose Go test cleanup failures such as unlinkat, sharing violations, and locked test executables after tests pass. Use on Windows, Linux, or macOS."
argument-hint: "[Go command or redacted error]"
---

# Troubleshoot Go test cleanup failures

## Key Rules

- Separate test results from the `go test` exit status. An `ok` line followed by a cleanup error does not make the command successful.
- Keep endpoint protection and real-time protection enabled by default. Never disable them or change managed security settings without device-owner or administrator approval.
- Preserve the configured Go cache and temporary-directory settings. Clean only artifacts owned by the specific run.
- Redact absolute paths, host details, security product names, and raw diagnostic logs before sharing findings publicly.

## Symptoms and causes

Go reports `ok` for the expected packages, then exits nonzero with `unlinkat`, a sharing violation, or another error deleting a generated test executable or its temporary build directory.
This is different from a failed assertion, build error, or package timeout.

If endpoint protection quarantines a test executable or reports a threat, treat that as a separate security alert, not a cleanup failure.
Do not restore or execute the quarantined file or disable protection; investigate through the device owner's security process.
`-work` does not prevent detection or make a quarantined executable runnable.
If quarantine prevents a Windows package test, record that package as unvalidated on Windows; an isolated Linux run may validate portable behavior but does not replace Windows validation.

| Environment | What to check |
|-------------|---------------|
| Windows | A test child process, endpoint scanner, or indexer can open an executable without permitting deletion. Trace opens and deletes for the failed artifact. |
| Linux or macOS | An open file generally does not block unlinking on a local filesystem. Check parent-directory permissions, read-only mounts, and network filesystems. |
| Any OS | If the directory is not empty, check for a process still writing into it. |

Local scanning and automatic cloud analysis or upload of unfamiliar executables may be separate features. A build-directory exception can stop local scanning without preventing cloud upload; cloud analysis can still access a generated executable and interfere with cleanup.
Matching security log timestamps and repeated failures are evidence of scanner involvement, but do not prove which process held a blocking handle. Use a process-level trace when possible; otherwise report the cause as suspected and state the evidence.

Start with `go test -count=1 math` as a standard-library control, then try the affected package.
`-count=1` bypasses Go's test-result cache but can still produce a binary the scanner has already seen. A passing repeat is not enough to rule out scanning of new binaries.

## Workarounds, in preferred order

1. **Keep the work directory.** Add `-work` to the failing command, for example `go test -work -count=1 math`. Go prints `WORK=...` and keeps that directory.
   Record the exit status, then delete only that run's printed directory once any handles are released.
   Don't use `-work` as an unattended default without a cleanup plan. It does not prevent scanning or cloud submission.
   For a full Windows test suite where cleanup locks are a concern, use `-work` and record the specific `WORK=` path for cleanup after the run.
2. **Use an isolated environment.** Run inside a VM or container with a matching Go version and keep generated executables on its own filesystem rather than a host bind mount.
   A Linux run can unblock portable checks, but does not validate Windows- or macOS-specific behavior; use the target OS for platform-specific tests.
   If tests need to write repository-local caches, use a disposable writable checkout rather than a read-only source mount.
3. **Compile and run one package's test binary separately.** Use `go test -c -o <output-file> <package>` with a unique, owned output file. Give the output an `.exe` extension on Windows.
   Run the binary from the package's source directory and pass flags such as `-test.v` directly. Quote dotted flags in PowerShell, for example `'-test.v'`.
   This separates launching the binary from Go's cleanup; delete the output when it is no longer in use. It is not a replacement for a multi-package or coverage run.
4. **Adjust endpoint protection only for a confirmed scanner conflict.** Keep endpoint protection and real-time protection enabled. If the device owner or administrator approves, scope an exception to generated test artifacts only.
   If a separate cloud-analysis or automatic-upload feature still handles the binaries, ask the administrator whether it supports a similarly scoped exception; a local build-directory exception does not necessarily cover cloud processing.
   Only change a separate cloud-analysis feature if policy permits and endpoint protection remains enabled. Otherwise, use the workarounds above.
   Do not exclude an entire drive or repository, and restore temporary settings after verification.

## Verify the outcome

- Rerun the same package set and test flags. Confirm all expected test results and exit status `0`; do not suppress a cleanup error or treat a successful retry as a permanent fix.
- If an exclusion or setting changed, verify that normal cleanup works with newly built executables and without `-work`. If using `-work`, verify the retained artifacts are eventually removed.
- Report whether the cause was confirmed or only suspected, which OS was tested, and whether the change fixed cleanup or only worked around it.
