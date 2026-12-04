# Test Speedup — Tasks

**Status**: Phases 2–8 implementation work is complete, including the Phase 8 regression-test
follow-up recorded in REPORT.md. CICD linters and `go vet` passed for the changed packages; test
execution remains pending in an approved isolated environment because endpoint protection
previously quarantined the Windows `file_size_limits` test binary. Phase 1 measurement gaps and
Linux verification remain pending. Phase 6 passed shuffled tests in all 29 changed non-E2E Go
packages; Docker-dependent E2E tests were not run. D2 isolated-fixture exceptions are documented
in REPORT.md. Windows full-suite measurements are recorded in REPORT.md Appendix E but show no
established overall improvement.

**Created**: 2026-12-03
**Last Updated**: 2026-12-04

## Phase 1: Measurement Baseline and Environment (E1/E2)

- [ ] Re-run the 14 E1 stall packages in isolation with `-json`. Accept when each is <1s, or record the cause.
- [ ] Record a per-test active-time baseline in `test-output/speedup/baseline.json`.
- [ ] Verify whether `shared/container` error-path tests start Docker (run with Docker stopped).

## Phase 2: PBKDF2 Hash Seam Sweep (C1)

- [x] Add hash/verify fields to the `mfa` TOTP, recovery-code and email-OTP services. Accept when the `mfa` package is <5s (verified at <1s).
- [x] Add a hasher seam to `clientauth`, `identity/rotation`, authz client rotation and idp `client_secret`.
- [x] Inject password hash/verify functions into IDP username/password authentication.
- [x] Switch authz `apis` tests to the fast hasher. Accept when the package is <10s (verified at <10s).
- [x] Keep one production-hasher wiring test per service.

## Phase 3: Crypto Fixture Sweep (C3/C2)

- [x] Use `ExportedNewTestGenerator` for structural and error tests in `apps-framework/tls`. The package passed two shuffled runs in 5.596s total.
- [x] Generate CA/leaf material once per package for clientauth CRL/OCSP tests.
- [x] Share TestMain RSA keys in `businesslogic`, `clientauth`, and `issuer`; reuse the existing pooled JWK generator in `jwkservice`.
- [x] Probability-gate 3072/4096 key sizes and limit `TestRSAKeyGenerationProperties` to 2048 bits.

## Phase 4: Filesystem and Process Seams (I1/I2/I3)

- [x] Convert 74 cicd_lint test files from `os.Chdir` to rooted checks and synthetic fixtures.
- [x] Keep one real-repository integration test per aggregator (`lint_fitness`, `lint_go`, `lint_deployments`).
- [x] Add a `goListFn` seam to `circular_deps` and `outdated_deps`.
- [x] Record the `circular_deps` runtime and verify it is <5s (2.615s on Windows).
- [x] Replace stdio/env globals in tests with `internalMain` injection.

## Phase 5: Time and Server Fixes (T1–T4)

- [x] Inject retry timing and an `afterFn`; inject telemetry provider initializers to avoid real exporter waits. Accept when telemetry is <5s (verified at <2s).
- [x] Use deterministic time/state seams for rate limit, cleanup, rotation and device-polling tests.
- [x] Replace the 77 targeted test `time.Sleep` calls with channel/WaitGroup sequencing.
- The targeted test sweep retains only intentional retry/backoff, timeout-fixture, E2E-polling and production-shutdown delays.
- [x] Inject an HTTP client into the OCSP no-server test.
- [x] Keep handler/middleware unit tests on Fiber `app.Test`; reuse TestMain-shared servers for lifecycle tests.
- [x] Load and cache the OpenAPI spec once per service package in `builder`.

## Phase 6: Database Fixes (D1/D2)

- [x] Rewrite the `application` provisioning tests as a seam table. Tests do not use Docker.
- [x] Move schema-sharding tests to `//go:build e2e`.
- [x] Replace per-test `setupTestDB` in `identity/repository/orm` with a TestMain-shared DB.
- [x] Sweep the 113 `NewInMemorySQLiteDB(t)` call sites. Share package DBs where tests can use orthogonal rows; retain isolated fixtures where shared state breaks test isolation, as documented in REPORT.md.

## Phase 7: Magic-Constant Semantic Sweep (S3)

- [x] Replace all misuses listed in REPORT.md §4 S3 with semantic constants.

## Phase 8: Regression Fitness Linters (X)

- [x] Add six regression fitness checks: ban CICD-test `os.Chdir`, expensive RSA test keys,
  unnamed RSA key sizes, invalid timeout multipliers, duplicate real-repository integration tests,
  and production password-hasher calls in tests.
- [x] Detect `StartPostgres(`/`provisionDatabase(` in `no_postgres_in_non_e2e` and narrow its allowlist.
- [x] Shrink `lint_gotest_test_sleep` exemptions to the remaining intentional case.
- [x] Refactor `file_size_limits` threshold, exclusion, counting, and injected-error tests; assert
  exact warning/error output and error identity through per-call seams.
- [x] Consolidate confirmed duplicate walk/callback failure cases in the related CICD linters.
- [x] Pass `lint-go`, `lint-go-test`, `lint-fitness`, two-pass `golangci-lint`, `go vet` for all
  15 changed Go packages, and `git diff --check`.
- [ ] Run shuffled tests for the changed packages in an approved isolated environment; do not
  rebuild the quarantined `file_size_limits` Windows test executable.

## Phase 9: Final Re-measure Against Budget

- [x] Run full-suite `-json` measurements on Windows for both revisions; see REPORT.md Appendix E.
- [ ] Repeat the comparison under controlled conditions; Windows run-to-run variance currently obscures any overall effect.
- [ ] Run the full suite with `-json` on Linux CI and compare with the baseline in `test-output/speedup/`.
- [ ] Confirm the acceptance criteria in plan.md.
