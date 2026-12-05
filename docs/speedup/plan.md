# Test Speedup — Plan

**Status**: Phases 2–8 implementation work is complete, including the Phase 8 regression-test
follow-up recorded in REPORT.md. CICD linters and `go vet` passed for the changed packages; test
execution for the affected Windows package remains blocked by the previously quarantined test
binary. Phase 1 measurement gaps and final Linux re-measurement remain pending. Phase 6 passed
shuffled tests in all 29 changed non-E2E Go packages; Docker-dependent E2E tests were not run. D2
retains isolated SQLite fixtures where package-shared state cannot preserve test isolation, as
documented in REPORT.md.

**Created**: 2026-12-03
**Last Updated**: 2026-12-04

## Problem

Unit test runtime is far over budget. The diagnosis is in [REPORT.md](REPORT.md):

- Historical per-test timing totals and rankings require recalculation; see the measurement correction in REPORT.md.
- 23 packages take over 15s.
- Package wall times vary up to 3.7× between runs on the Windows host.

## Approach

Fix one category at a time with a repo-wide sweep, not package by package:

1. Prefer seams: hashers, clocks, sleeps, fs.FS, subprocesses, stdio, env and DB/container factories.
2. Use parameterized happy/sad tables.
3. Sequence async tests deterministically, not with sleeps.
4. Lock each category in with a fitness linter.

## Budget

- Linux CI is the platform of record: <15s per package, <180s for the full unit suite.
- Unit tests: <1s active time each.
- Windows timings are informational only, measured per test from `go test -json`.

## Phases

### Phase 1: Measurement Baseline and Environment (E1/E2)

Re-run the E1 stall packages in isolation. Record a baseline of per-test active time from `-json`, with evidence under `test-output/speedup/`.

### Phase 2: PBKDF2 Hash Seam Sweep (C1)

Inject hash/verify functions into MFA, clientauth, secret rotation, authz client rotation, and IDP username/password and client-secret paths. Tests use fast hashers; production wiring remains covered.

### Phase 3: Crypto Fixture Sweep (C3/C2)

- Use the TLS stub generator for structural tests.
- Share CA/leaf material and RSA keys from TestMain; reuse the existing pooled JWK generator in `jwkservice`.
- Probability-gate 3072/4096-bit keys and keep the RSA property baseline at 2048 bits.

### Phase 4: Filesystem and Process Seams (I1/I2/I3)

- Use `fs.FS`/`fstest.MapFS` tables and remove `os.Chdir`.
- Add a `goListFn` seam.
- Use `internalMain` stdio/env injection.

### Phase 5: Time and Server Fixes (T1–T4)

- Inject retry timing and telemetry provider initializers; keep telemetry tests under five seconds.
- Inject an HTTP client into OCSP tests to avoid real network timeouts.
- Use Fiber `app.Test`, TestMain-shared servers and a cached OpenAPI spec.

### Phase 6: Database Fixes (D1/D2)

- Use the `provisionDatabaseInternal` stubs.
- Move PostgreSQL-specific sharding tests behind the `e2e` tag.
- Share a TestMain SQLite DB per package where tests can use isolated UUIDv7-owned rows; retain
  isolated SQLite fixtures when shared state breaks test isolation.

### Phase 7: Magic-Constant Semantic Sweep (S3)

Replace misused constants with semantic constants. Completed across the S3 inventory in
[REPORT.md](REPORT.md).

### Phase 8: Regression Fitness Linters (X) — Complete

Added the six new checks listed in REPORT.md §4 X and tightened the PostgreSQL and test-sleep
checks. The new checks cover CICD-test working-directory mutation, expensive RSA test keys,
named RSA key sizes, invalid timeout multipliers, duplicate real-repository integration tests,
and production password-hasher calls in tests.

### Phase 9: Final Re-measure Against Budget

Run the full suite with `-json` on Linux CI and Windows, and compare against the Phase 1 baseline.

## Acceptance Criteria

- Every package <15s on Linux CI; full unit suite <180s.
- No unit test ≥1s active time without an `integration`/`e2e` tag or a documented exception.
- Coverage and mutation thresholds are unchanged.
- The new linters pass on the repository.
