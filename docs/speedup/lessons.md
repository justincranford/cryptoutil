# Test Speedup — Lessons

**Status**: Phases 2–8 implementation work complete; Phase 1 measurement gaps, Phase 9, and Linux
re-measurement remain pending.

**Created**: 2026-12-03
**Last Updated**: 2026-12-04

## Diagnosis Lessons

- Package wall time on Windows is unreliable: the same packages varied 3.7× between runs. Use per-test active time from `go test -json`.
- Active time = `Elapsed` minus pause/cont intervals. Pass-event timestamps of parallel tests are late and inflate totals.
- Many trivial tests finishing in the same window indicates a machine-wide stall, not slow test logic.
- Seams often exist already but tests bypass them; check for existing seams before adding new ones.

## Phase 1: Measurement Baseline and Environment (E1/E2)

## Phase 2: PBKDF2 Hash Seam Sweep (C1)

- Reuse injected services from API handlers; constructing a default service inside each request bypasses test hash seams.
- Keep production hashing covered by explicit wiring tests while using fast test hashers for behavior tests.
- Preserve per-hash salt uniqueness in test hashers when tests share a database with unique hash constraints.

## Phase 3: Crypto Fixture Sweep (C3/C2)

- Share immutable RSA fixtures through TestMain; retain separate keys where tests require a signature mismatch.
- Use ECDSA for generic key-uniqueness checks, while keeping production RSA size-generation tests probability-gated.
- Reuse the `jwkservice` TestMain JWK generator and its existing key pools rather than creating another RSA fixture path.

## Phase 4: Filesystem and Process Seams (I1/I2/I3)

- Inject `go list` results and config environment lookups so tests avoid subprocess and process-environment mutation; retain one real `go list` integration test per linter.
- Route CLI output through `internalMain` and writer parameters instead of replacing process-global standard streams.
- Use shared magic constants in subprocess test arguments; `magic-usage` treats matching string literals as blocking.
- The Windows `circular_deps` package test completed in 2.615s. Endpoint protection quarantined the generated `file_size_limits` test binary, so that package remains unverified; do not retry the quarantined binary.

## Phase 5: Time and Server Fixes (T1–T4)

- Advance expiry and rate-limit state directly; use controlled ticks and completion/readiness channels instead of elapsed-time waits.
- Wait for cleanup goroutines to finish before closing their SQLite databases.
- SQLite in-memory tests using multi-connection pools need uniquely named shared-memory DSNs so every connection sees migrated tables.
- Keep intentional retry/backoff, timeout-fixture, E2E polling and production-shutdown delays outside the targeted unit-test sleep sweep.
- Inject retry delay/check functions and provider initializers so telemetry tests do not wait on unavailable collectors; preserve endpoint validation in the test initializer.
- Use a failing injected `http.RoundTripper` for OCSP no-server cases instead of network timeouts.
- Share parsed TLS fixtures through `test_help_tls` to avoid repeated certificate generation without creating a `server` ↔ `server/testutil` import cycle.
- Cache generated OpenAPI specs with `sync.Once`, including load errors, for the lifetime of each service package.

## Phase 6: Database Fixes (D1/D2)

- Share package SQLite fixtures only when tests scope their data to owned identifiers and do not
  depend on globally empty or mutable shared state.
- Keep isolated SQLite fixtures for tests whose global key-store assumptions, fixed identifiers,
  destructive lifecycle, or parallel transaction contention cannot be safely scoped.
- Error-path cleanup must use each model's `TableName()`; tests must never close a package-shared DB.

## Phase 7: Magic-Constant Semantic Sweep (S3)

- Use constants named for their meaning (RSA key size, test duration, SQLite pool, or property
  iteration count), not an unrelated value that happens to be numerically equal.

## Phase 8: Regression Fitness Linters (X)

- Share AST scanning, project-root discovery, and violation reporting across related fitness
  checks, while keeping shared support outside `lint_fitness/` so registry discovery does not
  mistake it for a registered checker.
- Keep allowlists path-specific and test that nearby packages remain checked; directory-wide
  exceptions can silently weaken architecture rules.
- For Go subprocess tests using `-work`, remove only the validated work path reported by that
  child process so retained build trees do not exhaust the configured temporary drive.
- Wrap delegated errors without changing successful `nil` results; `fmt.Errorf("%w", nil)` is not a
  success-preserving wrapper.
- Build exact threshold fixtures by total physical lines, independently verify their line count,
  and assert emitted warning/error text rather than only checking the returned error.
- Inject diagnostic writers per call instead of swapping process-global standard streams; assert
  sentinel propagation with `errors.Is` for both direct-walk and callback failures.
- A prior Windows endpoint-protection quarantine still blocks execution of the
  `file_size_limits` test binary. Use type-checking and static linters meanwhile, and do not retry
  the quarantined executable on that host.

## Phase 9: Final Re-measure Against Budget
