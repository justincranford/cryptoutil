# Test Speedup — Diagnosis and Categorization Report

**Status**: The diagnosis informed the PBKDF2, RSA, and sleep/time speedups. The Windows full-suite
remeasurement is complete but does not establish an overall runtime improvement; remaining work and
acceptance criteria are tracked in [plan.md](plan.md) and [tasks.md](tasks.md).

## 1. Evidence Sources

| Source | Date | Content | Use |
|---|---|---|---|
| `test-output/full_test.txt` | 2026-09-21 | `go test` text output (UTF-16), 327 packages | Package wall times; 174 packages >1s (157 ok, 17 FAIL) |
| `test-output/coverage-analysis/current-full-suite.json` | 2026-10-17 | `go test -json`, 365 packages, 7,622 top-level tests | Per-test active time, TestMain setup, stall detection |
| Repository grep sweeps of `*_test.go` | 2026-12-03 | Pattern counts per category | Sweep scope |

**Measurement correction**: Go test `Elapsed` already excludes a parallel test's pause. The prior
analysis subtracted that pause again, so its derived per-test times, rankings, totals, and percentages
throughout this report are unverified and must not be used for decisions without recalculation.
Package wall times are separate measurements.

## 2. Executive Summary

1. **Most of the original ranking is run-to-run environmental variance, not test logic.** The same
   160 packages took **4,179s** on 2026-09-21 and **1,141s** on 2026-10-17, a 3.7× difference.
   For example, `barrier` dropped from 224.2s to 1.7s, and about 20 `lint_fitness/*` packages
   dropped from 64–75s to 0.7–1.1s. Package wall time on a contended Windows host is not a
   reliable metric (E1/E2).
2. **On the faster run, 23 packages still exceed the 15s budget** and 597 tests have ≥1s of
   active time (3,502s in total). Of that time:
   - 31.5% is machine-wide stall (E1).
   - 36.7% is CPU-bound crypto: PBKDF2 (C1), real PKI generation (C3), RSA key generation (C2).
   - 11.0% is real servers or OpenAPI loading (T4).
   - 8.3% is real repo walks (I1).
   - The rest is DB, containers, telemetry, subprocesses and sleeps.
3. **The CPU-bound crypto is also the likely cause of the E1 stalls.** 85 trivial
   formatter/linter tests in 14 packages each took about 15s and all finished in the same
   ~2s window (2026-10-17 17:38:19.5–21.5 local). Removing C1–C3 reduces E1 as well.
4. **Seams already exist for most hot spots, but tests bypass them.** Examples:
   `provisionDatabaseInternal`, the TLS stub generator, `CheckInDir`, and the internal
   `hashPasswordInternal`/`verifyPasswordInternal` in `password.go`. The highest-leverage fix is
   to make tests use these seams, plus a few missing seams (hasher, sleep/clock, `go list`,
   exporter factory).
5. **Each category should be swept repo-wide in one pass and locked in with a fitness linter**,
   so the same issue is not rediscovered package by package.

## 3. Taxonomy

| Code | Category | Group | Primary fix pattern |
|---|---|---|---|
| E1 | Machine-wide stall (CPU saturation, AV/filesystem filter) | Environment | Remove CPU hogs; Linux as platform of record |
| E2 | Package overhead with no slow test (startup, compile/link, AV scan) | Environment | Measure per-test active time; ignore package wall on Windows |
| C1 | PBKDF2 (600k iterations) hashing in tests, O(N) verify loops | Crypto | Injected hash/verify functions (seam) |
| C2 | RSA/JWK key generation per test, 3072/4096-bit keys | Crypto | Shared TestMain keys, probability gating, ECDSA when algorithm is irrelevant |
| C3 | Real CA/leaf PKI hierarchy generation per test | Crypto | Stub generator; one production-wiring test |
| I1 | Real repository walk with `os.Chdir` | Filesystem | `fs.FS` + `fstest.MapFS` happy/sad tables |
| I2 | Subprocess exec (`go list`) | Process | `goListFn` seam with canned output |
| I3 | Process globals (stdio, env, cwd) blocking `t.Parallel()` | Process | `internalMain(args, stdin, stdout, stderr)`, injected getenv/getwd |
| T1 | Production retry/backoff with real delays (telemetry) | Time | Injected delay/after function, exporter factory seam |
| T2 | `time.Sleep`, polling and timeouts in tests | Time | Channels, WaitGroups, ready/done signals, clock seam |
| T3 | Real timeout used as a test oracle | Time | Injected clock / HTTP client; short-circuit |
| T4 | Real listeners, server lifecycles, OpenAPI loading | Time | Fiber `app.Test`, TestMain-shared server, cached spec |
| D1 | PostgreSQL testcontainers outside E2E | Database | Stub `startPostgresFn`; move PG-specific tests to `e2e` tag |
| D2 | Per-test SQLite DB + AutoMigrate | Database | TestMain-shared DB with UUIDv7-orthogonal rows |
| S1 | Standalone variant tests instead of tables | Hygiene | Parameterized happy/sad tables on one fixture |
| S2 | Non-deterministic "either outcome accepted" tests | Hygiene | Seams that force each branch |
| S3 | Magic-constant semantic misuse | Hygiene | Semantic constants |
| S4 | Seam exists but tests bypass it | Hygiene | Use existing seam |
| X | Enforcement gaps in fitness linters | Enforcement | New and tightened linters |

## 4. Findings by Category

### E1 — Machine-wide Stall

- **Symptom**: 85 tests in 14 unrelated packages each took about 15s, although their logic runs
  in milliseconds. Examples: `format_go/copyloopvar` (17 tests, 258s), `docs_validation`
  (15 tests, 220s), `format_gotest/thelper`, `lint_compose/*`, `format_go/enforce_any`.
- **Evidence**: all 85 finish within one ~2s window (17:38:19.5–21.5 local). They are
  independent processes, so a shared unblock event is the only consistent explanation.
- **Root cause (hypothesis, verify in Phase 1)**: CPU saturation from concurrent C1/C2/C3
  packages, plus the Windows endpoint-protection and filesystem filter on `t.TempDir()` file
  creation and test executables. A low-disk condition on the `GOTMPDIR` drive was also
  observed in other sessions.
- **Investigation**: measure CPU and process-level file activity before attributing stalls to a
  scanner. Keep endpoint protection enabled and preserve inherited Go environment values; use
  the [Go test cleanup skill](../../.github/skills/go-test-cleanup/SKILL.md) for confirmed cleanup conflicts.

### E2 — Package Overhead With No Slow Test

- **Symptom**: 105 of the 174 slow packages from the 2026-09-21 run contain no test with ≥1s of
  active time.
- **Evidence**: on the 2026-10-17 run, the same packages mostly take <2s. TestMain setup
  (package `start` → first `run`) is ≥1s in only 22 packages, 75s in total; the maximum is
  `identity-authz/server` at 8.4s and the next is `test_help_barrier` at 4.3s.
- **Possible causes**: binary startup, host contention, or scanning of freshly linked test
  executables. Scanner involvement has not been established.
- **Fix**: report per-test active time from `go test -json`, not package wall time; set the
  budget on Linux CI.

### C1 — PBKDF2 at 600k Iterations in Tests (97 tests, 558s)

- **Symptom**: worst offenders:
  - `mfa`: `TestRecoveryCodeService_RegenerateForUser` 80.8s, `TestTOTPService_StorageErrors`
    56.3s, `TestTOTPService_EnrollVerifyAndBackupCodes` 53.6s, `GetRemainingCount` 23.4s,
    `GenerateForUser` 20.4s, `Verify_*` 16–17s.
  - `identity-authz/server/apis`: about 90s total.
  - `clientauth`: about 42s total.
  - `identity/rotation`: 6.5s.
- **Root cause**: `cryptoutilSharedCryptoPassword.HashPassword` uses
  `PBKDF2DefaultIterations = 600000` (`internal/shared/magic/magic_crypto.go`). It is used for:
  - email OTPs (`mfa/email_otp_service.go`);
  - backup codes (`mfa/totp.go`; the in-code "SHA-256" comment is wrong);
  - recovery codes;
  - client secrets (`clientauth/pbkdf2_hasher.go`, `secret_hasher.go`, `basic.go`, `post.go`).

  Verification is a linear `VerifyPassword` loop over all stored codes (`mfa/totp.go`), so each
  verify costs O(N) × 600k iterations, and each test regenerates 10+ hashed codes.
- **Fix (chosen)**: add hash/verify function fields to the MFA, recovery-code, email-OTP,
  client-secret and rotation services, populated in the constructor with production functions.
  Tests inject a fast deterministic hasher. Exactly one test per service keeps the production
  hasher to cover the wiring. Production behaviour is unchanged. The internal seams already
  exist: `hashPasswordInternal(password, hashFn)` and `verifyPasswordInternal(..., verifyFn)` in
  `internal/shared/crypto/password/password.go`.
- **Sweep**: every production caller of `HashPassword`, `VerifyPassword`, `HashSecret` and
  `pbkdf2.Key`, and the tests that reach them through handlers (authz `apis`, idp
  `client_secret.go`).

### C2 — RSA/JWK Key Generation (65 tests, 264s)

- **Symptom**:
  - `keygen` `TestRSAKeyGenerationProperties` 21.6s: a gopter property test generating
    2048/3072/4096-bit keys ×10.
  - `businesslogic` SessionManager tests 9–12s each (119s total).
  - `clientauth` PrivateKeyJWT tests 4–8s.
  - `identity/issuer` and `sm-kms/server/jwkservice` 1.5–5.8s.
- **Sweep scope**: 74 RSA key-generation calls in tests, 60 of which pass the misnamed
  `cryptoutilSharedMagic.DefaultMetricsBatchSize` (=2048, a telemetry batch size); 72
  references to 3072/4096-bit keys in tests.
- **Fix**:
  - Generate keys once per package in TestMain (or use the existing keygen pool) and share them
    read-only.
  - Gate 3072/4096 with `TestProbTenth`/`TestProbQuarter`.
  - Use ECDSA P-256 when the algorithm is irrelevant to the behaviour under test.
  - Limit the property test to 2048 bits, plus probabilistic larger sizes.

### C3 — Real PKI Generation (71 tests, 465s)

- **Symptom**: about 20 tests in `apps-framework/tls` take 15–22s each: `TestWriteTLSConfigYAML_Generate_WritesConfigFile`, `TestGenerate_CategoryUniqueness`, `TestInitForService_HappyPath`, `TestInitForProduct_HappyPath`, `TestGenerate_SkeletonTemplate_DirCount`, `TestGenerate_ProtectsStagingDirectoryBeforeFirstWrite`, and others. Smaller hot spots: clientauth CRL/OCSP (3–11s) and `shared/crypto/tls` (1–2s).
- **Root cause**: each test builds the full multi-category CA/leaf hierarchy with the production
  generator, even when it only asserts directory counts, permissions or mappings. A stub
  generator already exists (`ExportedNewTestGenerator` with stub CA/encode functions).
- **Fix**: use the stub generator for structural, permission, mapping and error-path tests.
  Keep one production-wiring test per tier family, sharing TestMain-generated material.
  Generate CA/leaf pairs once per package for clientauth.

### I1 — Real Repository Walk With `os.Chdir` (102 tests, 292s)

- **Symptom**: `lint_fitness` `TestLint_Integration` 57.7s (FAILED in that run), `lint_go`
  `TestLint_Integration` 39.4s, `lint_deployments` `TestLint_WithInvalidDir` 10.5s. Many
  linter packages take 1–5s per test.
- **Sweep scope**: 74 cicd_lint test files `os.Chdir` to the real repo root and run `Check(logger)`
  across the whole repository; 199 `os.Chdir` hits in 82 test files; 292 repo-walk hits in 92
  test files.
- **Root cause**: real I/O over the whole repository (with an AV scan of every read), repeated
  per test. `os.Chdir` is process-global, so these tests cannot use `t.Parallel()`.
- **Fix**: call `CheckInDir(logger, fs.FS)` or the existing walk-function seams with
  `fstest.MapFS` happy/sad tables. Keep exactly one real-repository integration test per
  aggregator (`lint_fitness`, `lint_go`, `lint_deployments`). Remove all `os.Chdir`.

### I2 — Subprocess Exec (4 tests, 57s)

- **Symptom**: `circular_deps` `TestCheck_CacheStates` 46.0s.
- **Root cause**: `circular_deps.go` and `outdated_deps.go` run `exec.Command("go", "list", ...)`
  directly.
- **Fix**: a `goListFn` function parameter with canned JSON fixtures; one integration test per
  linter.

### I3 — Process Globals

- **Sweep scope**: 115 stdio-global references in 23 test files, 20 `Setenv` calls in 7 files,
  plus the `os.Chdir` from I1. All of these force sequential tests.
- **Fix**: `internalMain(args, stdin, stdout, stderr)` (already mandatory for CLIs); inject
  getenv/getwd.

### T1 — Telemetry Retry/Exporter Waits (6 tests, 73s)

- **Symptom**: `TestCheckSidecarHealthWithRetry_AllRetriesFail` 10s;
  `TestTelemetryService_GRPC/GRPCS/OTLPEnabled*` 13.6s each (×4).
- **Root cause**: `checkSidecarHealthWithRetry` (`internal/shared/telemetry/telemetry_service_helpers.go`)
  waits `time.After(DefaultSidecarHealthCheckRetryDelay)` × 5 retries with no seam. Real OTLP
  exporters wait out their connect and shutdown budgets.
- **Fix**: inject retry delay, max attempts and an `afterFn`; add an exporter-factory seam; test
  the success and failure sequences deterministically.

### T2/T3 — Sleeps, Polling and Timeout Oracles (11 tests, 35s direct; amplifies E1)

- **Sweep scope**:
  - 77 `time.Sleep` calls in 43 test files. Worst files: `listener/admin_concurrent_test.go` (6),
    `telemetry_service_test.go` (5), `admin_test.go` (4), `certificates_test.go` (4),
    `logger_test.go` (4), authz `cleanup_test.go` (3). They include 8 × 500ms rate-limit
    sleeps and 2s/3s sleeps.
  - 34 `time.After`/timers, 19 `Eventually`, 135 `context.WithTimeout`.
- **Examples**:
  - `TestDeviceAuthorizationFlow_SlowDown` 8.6s waits out the real polling interval.
  - `TestOCSPRevocationChecker_CheckRevocation_NoOCSPServer` 11s uses a real network timeout
    expressed as `DefaultSidecarHealthCheckMaxRetries*time.Second`.
- **Fix**:
  - Add a `nowFn`/clock seam for expiry, rate limit, rotation and polling.
  - Replace sleeps with channel/WaitGroup sequencing and ready/done signals.
  - Inject the HTTP client/dialer so "no server" fails immediately.

### T4 — Real Servers, Listeners and OpenAPI Loading (70 tests, 386s)

- **Symptom**:
  - `builder` `TestOpenAPIConfig_CreateRequestValidatorMiddleware` 25.6s,
    `TestBarrierConfig_Validate` 22.7s, `TestNewDefaultSecurityHeadersConfig` 16.3s.
  - `server` `TestPublicServerBase_Shutdown_AlreadyShutdown` 22.5s.
  - `e2e_infra` `TestDefaultTestmainFactoryDeps_ClosureBodies` 17.8s.
  - `listener` tests 4–6s each.
  - `TestAuthzServer_StartupShutdown` 3.5s.
  - `identity-rs`/`identity-idp` admin endpoint tests 2–3s.
- **Sweep scope**: 126 listen/start hits in 69 test files.
- **Root cause**: real HTTPS listeners with TLS material generation, shutdown waits bounded by
  timeouts, and OpenAPI spec load/validation repeated per subtest. The builder package's
  trivial config tests also land inside the stall window.
- **Fix**:
  - Use Fiber `app.Test` for handler and middleware tests.
  - Start one TestMain server per package for lifecycle tests.
  - Signal shutdown with channels, not timeouts.
  - Load the OpenAPI spec once per package.

### D1 — PostgreSQL Testcontainers Outside E2E (6 tests, 76s)

| File | Tests | What is really tested | Classification | Fix |
|---|---|---|---|---|
| `apps-framework/service/server/application/application_listener_db_test.go` | `TestProvisionDatabase_PostgreSQLContainerRequired` (57.6s), `..._ContainerPreferred` | Provisioning decision logic (required/preferred/fallback) | **Not PostgreSQL-specific; replace with seam** | Call `provisionDatabaseInternal` with a stub `startPostgresFn`, `sqlOpenFn` and `gormOpenFn`; table of required/preferred × success/failure. SQLite is not needed. The current tests accept either outcome (S2). |
| `.../application/application_listener_shutdown_test.go` | `TestOpenPostgreSQL_WithContainer` (22.8s) | Open/close wiring | **Not PostgreSQL-specific; replace with seam** | Stub `sqlOpenFn`/`gormOpenFn` |
| `internal/shared/database/sharding_test.go` (no build tag) | Schema-level sharding: `CREATE SCHEMA`, `search_path`, `DropTenantSchema` | **Genuinely PostgreSQL-specific** (SQLite has no schemas) | Move to `//go:build e2e`; keep config/validation/row-level cases as SQLite or pure unit tests |
| `internal/shared/container/*_test.go` | Container helper error paths and cleanup | Container helper itself (mostly injected fakes) | **Infrastructure tests; keep seams** | Verify that the `StartPostgres`/`SetupSharedPostgresContainer`/`NewPostgresTestContainer` calls in `container_error_paths_test.go` never start Docker (cancelled context); otherwise move them behind `e2e` |
| `apps-framework/service/test_help_db/database_postgres_test.go` | Helper error paths | Helper wiring via `WithDeps`/`TestHooks` | **Already seam-based** | None |
| `*_postgres_e2e_test.go` (PKI, migrations) | Real PostgreSQL behaviour | PostgreSQL-specific | **Correct** (`//go:build e2e`) | None |

### D2 — Per-test SQLite + AutoMigrate (80 tests, 193s)

- **Symptom**: trivial repository CRUD tests take 2–5s. Examples: `identity/repository/orm`
  `TestTokenRepository_RevokeByTokenValue` 4.9s and `TestUserRepository_Delete` 4.8s; framework
  `repository` and `realm` tests take 2–3.4s.
- **Root cause**: `identity/repository/orm/test_helpers_test.go` `setupTestDB(t)` creates a new
  in-memory DB and AutoMigrates about 20 models per test (105 call sites). Repo-wide there are
  113 `NewInMemorySQLiteDB(t)` calls in 68 test files. On top of that, parallel writers
  serialize on the SQLite single-writer lock (`busy_timeout`), and 12 test sites set
  `SetMaxOpenConns(1)`.
- **Fix**: a TestMain-shared DB per package (migrated once) with UUIDv7-orthogonal rows where
  test assumptions permit it. The identity ORM package now uses this pattern.
- **Isolation exceptions**: retain isolated SQLite fixtures when tests depend on an empty or
  mutable package-wide key store, fixed credential IDs, destructive lifecycle state, or parallel
  write patterns that contend on SQLite's single-writer lock. Do not force a shared DB by weakening
  assertions or adding unsafe global cleanup. Closed/corrupt DB tests continue to use
  `NewClosedSQLiteDB`.
- **Validation**: shuffled tests passed in all 29 changed non-E2E Go packages (4,458 tests); the
  Docker-independent rotation lifecycle test passed separately. Docker-dependent E2E tests were
  not run.

### S1–S4 — Test Hygiene

- **S1 Standalone variants**: for example, the `mfa` tests `Verify_InvalidCode`,
  `Verify_AlreadyUsed`, `GetRemainingCount` and `GenerateForUser` each regenerate and hash a full
  code set. Fix: one fixture per package, with parameterized happy/sad tables.
- **S2 Non-deterministic outcomes**: the application container tests pass whether or not Docker
  is available. Fix: seams that force each branch.
- **S3 Magic-constant semantic misuse** (fix in a single sweep):

  | Misuse | Hits | Intended meaning |
  |---|---:|---|
  | `rsa.GenerateKey(crand.Reader, DefaultMetricsBatchSize)` | 60 | RSA 2048 key size |
  | `time.Sleep(IMMaxUsernameLength*time.Millisecond)` | 10 | Short test delay |
  | `time.Sleep(JoseJADefaultMaxMaterials*time.Millisecond)` | 10 | Short test delay |
  | `time.Sleep(JoseJAMaxMaterials*time.Millisecond)` | 4 | Short test delay |
  | `DefaultSidecarHealthCheckMaxRetries*time.Millisecond`/`*time.Second` (incl. OCSP timeout) | 4+ | Test timeout |
  | `IdentityDefaultIdleTimeoutSeconds*time.Millisecond` | 2 | Test delay |
  | `SetMaxOpenConns(DefaultSidecarHealthCheckMaxRetries)` / `(JoseJADefaultMaxMaterials)` | 3 | SQLite pool size |
  | `params.MinSuccessfulTests = JoseJADefaultMaxMaterials` | 1+ | Property-test iteration count |

- **S4 Bypassed seams**: `provisionDatabaseInternal`, `ExportedNewTestGenerator`, `CheckInDir`,
  `checkInDir(walkFn)`, and `hashPasswordInternal`/`verifyPasswordInternal`.

### X — Enforcement Gaps

| Existing linter | Gap | Recommendation |
|---|---|---|
| `lint_gotest_test_sleep` | Exempts whole families (rate limiter, session cleanup, key rotation, pools, telemetry/sidecar) | Shrink exemptions once clock seams land |
| `no_postgres_in_non_e2e` | Bans `postgres.Run`/`NewPostgresTestContainer` but not `StartPostgres(` or real `provisionDatabase(`; allowlists all of `shared/database/` | Add patterns; narrow the allowlist to `shared/container/` |

New fitness linters to propose:
1. Ban `os.Chdir` in `internal/apps-tools/cicd_lint/**/*_test.go`.
2. Ban RSA ≥3072 key generation in tests outside `shared/crypto/keygen`, unless probability-gated.
3. Require RSA key-size arguments to come from `RSA*KeySize`-style constants.
4. Ban non-duration magic constants multiplied into `time.Sleep`/`WithTimeout` durations.
5. Allow at most one real-repository integration test (`Check(logger)` / `os.Getwd`-rooted walk)
   per linter package.
6. Ban production `HashPassword`/`VerifyPassword` calls in tests of services that expose a hasher seam.

#### Phase 8 regression-test follow-up (2026-12-04)

The `file_size_limits` tests now check exact physical-line boundaries (300, 301, 500, and 501),
prove warning/error report output through an injected writer, cover both generated-file suffixes,
and verify error identity for counting, traversal, callback, and repository-boundary failures.
The unused `findProjectRoot` helper and dangling sequential-exemption comment in that test file
were removed.

The CICD test sweep found equivalent separate walk/callback failure tests in 14 related packages.
Those cases were parameterized with `errors.Is` assertions where the production path wraps the
injected error. Other package-local project-root helpers were not removed without confirming they
were unused. No process-global standard-stream replacement was added.

**Validation**: `lint-go-test`, `lint-fitness`, `lint-go`, documentation/text linters,
`go vet -work` for all 15 changed Go packages, both `golangci-lint` passes
(`--fix --new-from-rev=HEAD~1` followed by verification without `--fix`), and
`git diff --check` passed. The Windows test suite was not run because the `file_size_limits` test
executable was previously quarantined by endpoint protection. Test execution remains pending in
an approved isolated environment.

## 5. Budget Recommendation

- **Platform of record**: Linux CI (`ci-test`), as in the existing testing instructions: <15s per
  package, <180s for the full unit suite.
- **Per-test**: <1s active time for unit tests. Anything above needs a seam, a shared fixture, or
  an `integration`/`e2e` tag.
- **Windows**: informational only. Track per-test active time from `go test -json`, not package
  wall time.

## 6. Prioritized Sweep Order

| Priority | Category | Direct active time recoverable | Why first |
|---:|---|---:|---|
| 1 | C1 PBKDF2 seam | ~558s | Largest single cause; also feeds E1 |
| 2 | C3 PKI stub generator | ~465s | Seam already exists; also feeds E1 |
| 3 | C2 RSA shared keys | ~264s | Mechanical sweep; fixes S3 RSA misuse at the same time |
| 4 | T4 servers/OpenAPI | ~386s | Fiber `app.Test` pattern is mandated already |
| 5 | I1/I2 repo walk / `go list` | ~349s | Unblocks `t.Parallel()` in 74 files |
| 6 | D1/D2 database | ~269s | Removes Docker from unit runs; shared TestMain DB |
| 7 | T1/T2/T3 time | ~108s direct | Removes flakiness; enables tightening the sleep linter |
| 8 | S3 magic-constant sweep | — | Clarity; enables reliable grep sweeps |
| 9 | X linters | — | Prevents regression |
| — | E1/E2 | ~1,102s (indirect) | Expected to largely disappear after priorities 1–4; re-measure |

## 7. Known Uncertainties

- E1's root cause is inferred from timestamps (all 85 tests finish together); it has not been
  measured with CPU or AV tracing.
- C1 attribution for `identity-authz/server/apis` handler tests (1–8s) assumes client-secret
  verification is on their path; confirm with a profile.
- Whether `container_error_paths_test.go` ever starts Docker needs a run with Docker stopped.
- The 2026-09-21 run includes 14 PKI-CA packages that have since been consolidated into
  `sm-kms`.

## Appendix A — Active Time by Category

Historical estimates from the 2026-10-17 JSON run; the pause-subtraction method was incorrect,
so the counts, timings, shares, and ranking below are unverified.

| Category | Name | Tests | Active s | Share |
|---|---|---:|---:|---:|
| E1 | Environmental stall (machine-wide) | 85 | 1102.4 | 31.5% |
| C1 | PBKDF2 600k-iteration hashing in tests | 97 | 558.1 | 15.9% |
| C3 | Real PKI/certificate generation | 71 | 465.2 | 13.3% |
| T4 | Real servers/listeners/OpenAPI loading | 70 | 385.5 | 11.0% |
| I1 | Real repo walk / os.Chdir | 102 | 291.7 | 8.3% |
| C2 | RSA/JWK key generation | 65 | 264.1 | 7.5% |
| D2 | Per-test SQLite + AutoMigrate | 80 | 192.8 | 5.5% |
| D1 | PostgreSQL testcontainer | 6 | 76.2 | 2.2% |
| T1 | Telemetry retry/exporter waits | 6 | 73.2 | 2.1% |
| I2 | Subprocess exec (go list) | 4 | 57.3 | 1.6% |
| T2 | Sleeps/timeouts/polling | 11 | 35.4 | 1.0% |
| **Total** | | **597** | **3501.8** | 100% |

## Appendix B — Top 60 Tests by Active Time

| # | Active s | Elapsed s | Cat | Package | Test | Result |
|---:|---:|---:|---|---|---|---|
| 1 | 80.80 | 83.50 | C1 | `internal/apps/identity/mfa` | `TestRecoveryCodeService_RegenerateForUser` | pass |
| 2 | 57.72 | 57.72 | I1 | `internal/apps-tools/cicd_lint/lint_fitness` | `TestLint_Integration` | fail |
| 3 | 57.60 | 57.60 | D1 | `internal/apps-framework/service/server/application` | `TestProvisionDatabase_PostgreSQLContainerRequired` | pass |
| 4 | 56.29 | 56.61 | C1 | `internal/apps/identity/mfa` | `TestTOTPService_StorageErrors` | pass |
| 5 | 53.59 | 58.50 | C1 | `internal/apps/identity/mfa` | `TestTOTPService_EnrollVerifyAndBackupCodes` | pass |
| 6 | 45.99 | 45.99 | I2 | `internal/apps-tools/cicd_lint/lint_fitness/circular_deps` | `TestCheck_CacheStates` | pass |
| 7 | 39.37 | 39.37 | I1 | `internal/apps-tools/cicd_lint/lint_go` | `TestLint_Integration` | pass |
| 8 | 25.56 | 26.11 | T4 | `internal/apps-framework/service/server/builder` | `TestOpenAPIConfig_CreateRequestValidatorMiddleware` | pass |
| 9 | 23.42 | 24.31 | C1 | `internal/apps/identity/mfa` | `TestRecoveryCodeService_GetRemainingCount` | pass |
| 10 | 22.74 | 23.18 | T4 | `internal/apps-framework/service/server/builder` | `TestBarrierConfig_Validate` | pass |
| 11 | 22.47 | 23.15 | T4 | `internal/apps-framework/service/server` | `TestPublicServerBase_Shutdown_AlreadyShutdown` | pass |
| 12 | 21.79 | 21.79 | C3 | `internal/apps-framework/tls` | `TestWriteTLSConfigYAML_Generate_WritesConfigFile` | pass |
| 13 | 21.62 | 21.63 | C2 | `internal/shared/crypto/keygen` | `TestRSAKeyGenerationProperties` | pass |
| 14 | 21.58 | 21.66 | C3 | `internal/apps-framework/tls` | `TestGenerate_ProtectsStagingDirectoryBeforeFirstWrite` | pass |
| 15 | 21.45 | 21.45 | C3 | `internal/apps-framework/tls` | `TestGenerate_CategoryUniqueness` | pass |
| 16 | 20.40 | 20.44 | C1 | `internal/apps/identity/mfa` | `TestRecoveryCodeService_GenerateForUser` | pass |
| 17 | 19.94 | 21.36 | C3 | `internal/apps-framework/tls` | `TestProductionGenerator_GenerateSkeletonTemplate` | pass |
| 18 | 19.81 | 20.46 | C3 | `internal/apps-framework/tls` | `TestInitForProduct_HappyPath` | pass |
| 19 | 19.54 | 20.54 | C3 | `internal/apps-framework/tls` | `TestInitForService_HappyPath` | pass |
| 20 | 19.17 | 19.17 | C3 | `internal/apps-framework/tls` | `TestGenerate_RejectsOverlyPermissiveStagedPrivateKey` | pass |
| 21 | 18.92 | 20.34 | C3 | `internal/apps-framework/tls` | `TestGenerate_SkeletonTemplate_DirCount` | pass |
| 22 | 18.06 | 18.39 | C3 | `internal/apps-framework/tls` | `TestGenerate_CategoryMapping` | pass |
| 23 | 17.77 | 17.78 | E1 | `internal/apps-framework/service/testing/e2e_infra` | `TestDefaultTestmainFactoryDeps_ClosureBodies` | pass |
| 24 | 17.45 | 17.77 | C1 | `internal/apps/identity/mfa` | `TestRecoveryCodeService_Verify_AlreadyUsed` | pass |
| 25 | 16.26 | 22.34 | T4 | `internal/apps-framework/service/server/builder` | `TestNewDefaultSecurityHeadersConfig` | pass |
| 26 | 16.20 | 18.00 | C1 | `internal/apps/identity/mfa` | `TestRecoveryCodeService_Verify_InvalidCode` | pass |
| 27 | 15.76 | 16.65 | C1 | `internal/apps/identity/mfa` | `TestTOTPService_FailuresAndStepUp` | pass |
| 28 | 15.58 | 15.58 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_WithLoopVarCopy` | pass |
| 29 | 15.56 | 15.56 | E1 | `internal/apps-tools/cicd_lint/format_go` | `TestFormat_WithFiles` | pass |
| 30 | 15.56 | 15.56 | E1 | `internal/apps-tools/cicd_lint/format_go` | `TestFormat_WithEnforceAnyModification` | pass |
| 31 | 15.56 | 15.56 | E1 | `internal/apps-tools/cicd_lint/format_go` | `TestFormat_ErrorPath` | pass |
| 32 | 15.54 | 15.54 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestExtractSourceChunks_SkipsNonMatchingFiles` | pass |
| 33 | 15.52 | 15.52 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestValidatePropagation_MissingArchFile` | pass |
| 34 | 15.52 | 15.55 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_OuterVarShadow` | pass |
| 35 | 15.50 | 15.54 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVar_WalkError` | pass |
| 36 | 15.47 | 15.47 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestProcessGoFile_WriteError` | pass |
| 37 | 15.46 | 15.54 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_RhsIsNotIdent` | pass |
| 38 | 15.46 | 15.51 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestExtractSourceChunks_SortsFileLists` | pass |
| 39 | 15.42 | 15.50 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_ReadOnlyFile` | pass |
| 40 | 15.38 | 15.43 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestEnforceAny_WithModifications` | pass |
| 41 | 15.35 | 15.40 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestProcessGoFile_NoChanges` | pass |
| 42 | 15.33 | 15.40 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestProcessGoFile_WithChanges` | pass |
| 43 | 15.29 | 15.62 | C3 | `internal/apps-framework/tls` | `TestGenerate_ExistingMaterialIsNotRotated` | pass |
| 44 | 15.26 | 15.42 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestExtractSourceChunks_SkillReadError` | pass |
| 45 | 15.25 | 15.42 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVar_SupportedVersion` | pass |
| 46 | 15.22 | 15.34 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestEnforceAny_WithModificationsViaEnforceAny` | pass |
| 47 | 15.17 | 15.40 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_EmptyBody` | pass |
| 48 | 15.15 | 15.38 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_LhsNotRhs` | pass |
| 49 | 15.13 | 15.36 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestValidateCoverage_ViolationsSortedByChunkAndFile` | pass |
| 50 | 15.13 | 15.61 | C3 | `internal/apps-framework/tls` | `TestValidateTargetDir_FileInsteadOfDir` | pass |
| 51 | 15.11 | 15.36 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_ParseError` | pass |
| 52 | 15.05 | 15.33 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestIsLoopVarCopy` | pass |
| 53 | 15.05 | 15.26 | E1 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | `TestEnforceAny_NoModifications` | pass |
| 54 | 15.01 | 15.31 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVarInFile_KeyCopy` | pass |
| 55 | 15.00 | 15.30 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVar_SkipsExcludedDirectories` | pass |
| 56 | 14.99 | 15.29 | E1 | `internal/apps-tools/cicd_lint/docs_validation` | `TestValidateCoverage_ManifestLoadError` | pass |
| 57 | 14.95 | 15.27 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVar_EmptyDir` | pass |
| 58 | 14.93 | 15.26 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFix_WithSyntaxErrorFile` | pass |
| 59 | 14.90 | 15.25 | E1 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | `TestFixCopyLoopVar_ParseError` | pass |
| 60 | 14.88 | 15.60 | C3 | `internal/apps-framework/tls` | `TestGenerate_PSIDCerts_GetRealmsError` | pass |

## Appendix C — Packages Over the 15s Budget (2026-10-17 run)

| # | Package | Wall s | Tests | Dominant | Secondary |
|---:|---|---:|---:|---|---|
| 1 | `internal/apps-framework/service/server/application` | 95.9 | 91 | D1 (73s) | T4 (29s), C2 (10s) |
| 2 | `internal/apps/identity/mfa` | 86.2 | 60 | C1 (346s) | — |
| 3 | `internal/apps/identity-authz/server/apis` | 79.2 | 252 | C1 (90s) | T4 (12s) |
| 4 | `internal/apps-tools/cicd_lint/lint_fitness/circular_deps` | 58.7 | 14 | I2 (57s) | — |
| 5 | `internal/apps-tools/cicd_lint/lint_fitness` | 57.8 | 4 | I1 (58s) | — |
| 6 | `internal/apps-tools/cicd_lint/lint_go` | 39.5 | 3 | I1 (39s) | — |
| 7 | `internal/apps-framework/service/server/builder` | 35.7 | 143 | T4 (157s) | C2 (22s) |
| 8 | `internal/apps-framework/tls` | 30.4 | 76 | C3 (334s) | — |
| 9 | `internal/apps-framework/service/server/listener` | 25.0 | 103 | T4 (22s) | — |
| 10 | `internal/apps-framework/service/server` | 24.4 | 68 | T4 (69s) | — |
| 11 | `internal/shared/crypto/keygen` | 24.1 | 41 | C2 (24s) | — |
| 12 | `internal/apps-tools/cicd_lint/lint_deployments` | 21.9 | 242 | E1 (11s) | I1 (2s) |
| 13 | `internal/apps-tools/cicd_lint/docs_validation` | 18.2 | 116 | E1 (220s) | I1 (54s) |
| 14 | `internal/apps-framework/service/testing/e2e_infra` | 18.1 | 34 | T4 (25s) | E1 (18s) |
| 15 | `internal/apps/sm-kms/server/pki/crypto` | 18.1 | 20 | C3 (3s) | — |
| 16 | `internal/apps/identity-authz/clientauth` | 17.7 | 128 | C1 (42s) | C3 (41s), C2 (26s) |
| 17 | `internal/apps-framework/service/server/businesslogic` | 16.9 | 158 | C2 (119s) | — |
| 18 | `internal/apps-tools/cicd_lint/format_go` | 15.8 | 6 | E1 (47s) | — |
| 19 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | 15.8 | 23 | E1 (258s) | — |
| 20 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | 15.7 | 11 | E1 (92s) | — |
| 21 | `internal/apps-tools/cicd_lint/format_go/enforce_time_now_utc` | 15.6 | 3 | E2 | — |
| 22 | `internal/apps/identity-authz/server` | 15.2 | 34 | T4 (2s) | — |
| 23 | `internal/apps-framework/service/test_help_barrier` | 15.0 | 6 | C2 (2s) | — |

## Appendix D — All 174 Packages Over 1s (2026-09-21 run) Mapped to Category

`Sep-21 s` comes from `test-output/test-timings-over-1-second.md`, built from `full_test.txt`. `Oct-17 s` is the package `Elapsed` from the JSON run; `—` means the package no longer exists (for example, PKI-CA was consolidated into sm-kms). `E2` means no test in the package reached 1s active time.

| Rank | Package | Sep-21 s | Oct-17 s | Result | Dominant | Secondary |
|---:|---|---:|---:|---|---|---|
| 1 | `internal/apps-framework/service/server/barrier` | 224.2 | 1.7 | ok | D2 (1s) | — |
| 2 | `internal/apps/identity/mfa` | 169.6 | 86.2 | ok | C1 (346s) | — |
| 3 | `internal/apps-framework/service/server/application` | 167.9 | 95.9 | FAIL | D1 (73s) | T4 (29s), C2 (10s) |
| 4 | `internal/apps-tools/cicd_lint/lint_deployments` | 163.1 | 21.9 | ok | E1 (11s) | I1 (2s) |
| 5 | `internal/apps-framework/tls` | 159.2 | 30.4 | ok | C3 (334s) | — |
| 6 | `internal/apps-tools/cicd_lint/docs_validation` | 122.0 | 18.2 | ok | E1 (220s) | I1 (54s) |
| 7 | `internal/apps-tools/cicd_lint/lint_fitness/cgo_free_sqlite` | 115.1 | 5.5 | FAIL | I1 (2s) | — |
| 8 | `internal/apps-framework/service/server/builder` | 93.7 | 35.7 | ok | T4 (157s) | C2 (22s) |
| 9 | `internal/apps-tools/cicd_lint/lint_fitness/circular_deps` | 93.2 | 58.7 | ok | I2 (57s) | — |
| 10 | `internal/apps/identity-authz/server/apis` | 85.7 | 79.2 | FAIL | C1 (90s) | T4 (12s) |
| 11 | `internal/apps-tools/cicd_lint/lint_fitness/apps_ps_id_template` | 82.1 | 2.7 | ok | I1 (18s) | — |
| 12 | `internal/apps-tools/cicd_lint/lint_fitness/check_skeleton_placeholders` | 81.5 | 2.7 | ok | E2 | — |
| 13 | `internal/apps/pki-ca/server` | 75.3 | — | FAIL | E2 | — |
| 14 | `internal/apps-tools/cicd_lint/lint_fitness/apps_ps_id_server_package` | 74.4 | 0.8 | ok | E2 | — |
| 15 | `internal/apps-tools/cicd_lint/lint_fitness/admin_bind_address` | 72.0 | 1.1 | ok | E2 | — |
| 16 | `internal/apps-tools/cicd_lint/lint_fitness/apps_ps_id_swagger_presence` | 70.7 | 0.8 | ok | E2 | — |
| 17 | `internal/apps-tools/cicd_lint/lint_fitness/apps_ps_id_test_patterns` | 70.1 | 0.8 | ok | E2 | — |
| 18 | `internal/apps-tools/cicd_lint/lint_fitness/apps_ps_id_required_files` | 68.3 | 0.8 | ok | E2 | — |
| 19 | `internal/apps-tools/cicd_lint/lint_fitness/apps_product_template` | 67.7 | 0.8 | ok | E2 | — |
| 20 | `internal/apps-tools/cicd_lint/lint_fitness/apps_product_no_service_dirs` | 66.7 | 0.8 | ok | E2 | — |
| 21 | `internal/apps-tools/cicd_lint/lint_fitness/apps_suite_template` | 65.3 | 0.7 | ok | E2 | — |
| 22 | `internal/apps-tools/cicd_lint/lint_fitness/archive_detector` | 65.2 | 1.0 | ok | E2 | — |
| 23 | `internal/apps-tools/cicd_lint/lint_fitness/banned_product_names` | 65.0 | 0.8 | ok | E2 | — |
| 24 | `internal/apps-tools/cicd_lint/lint_fitness/api_path_registry` | 64.4 | 0.8 | ok | E2 | — |
| 25 | `internal/apps-tools/cicd_lint/lint_fitness/bind_address_safety` | 63.7 | 1.7 | ok | E2 | — |
| 26 | `internal/apps-tools/cicd_lint/lint_fitness` | 49.9 | 57.8 | ok | I1 (58s) | — |
| 27 | `internal/apps-tools/cicd_lint/lint_fitness/cicd_coverage` | 48.9 | 1.2 | ok | E2 | — |
| 28 | `internal/apps-tools/cicd_lint` | 41.8 | 13.8 | ok | I1 (3s) | — |
| 29 | `internal/apps-framework/service/server/businesslogic` | 41.6 | 16.9 | ok | C2 (119s) | — |
| 30 | `internal/apps-tools/cicd_lint/lint_fitness/config_rules` | 37.6 | 2.2 | ok | I1 (28s) | — |
| 31 | `internal/apps-framework/service/server` | 36.2 | 24.4 | FAIL | T4 (69s) | — |
| 32 | `internal/apps-framework/service/server/listener` | 35.6 | 25.0 | FAIL | T4 (22s) | — |
| 33 | `internal/apps-tools/cicd_lint/lint_compose/admin_port_exposure` | 32.4 | 11.0 | ok | E1 (75s) | — |
| 34 | `internal/apps-tools/cicd_lint/lint_compose/docker_secrets` | 32.2 | 10.6 | ok | E1 (63s) | — |
| 35 | `internal/apps-tools/cicd_lint/format_gotest/thelper` | 32.2 | 11.1 | ok | E1 (120s) | — |
| 36 | `internal/apps-tools/cicd_lint/lint_compose` | 32.0 | 11.0 | ok | E1 (86s) | — |
| 37 | `internal/apps-tools/cicd_lint/format_go/copyloopvar` | 32.0 | 15.8 | ok | E1 (258s) | — |
| 38 | `internal/apps-tools/cicd_lint/format_go/enforce_time_now_utc` | 31.8 | 15.6 | ok | E2 | — |
| 39 | `internal/apps-tools/cicd_lint/format_go/magic_usage_fix` | 31.7 | — | ok | E2 | — |
| 40 | `internal/apps-tools/cicd_lint/format_gotest` | 31.6 | 13.2 | ok | E2 | — |
| 41 | `internal/apps-tools/cicd_lint/lint_fitness/config_overlay_freshness` | 31.5 | 3.8 | FAIL | I1 (2s) | — |
| 42 | `internal/apps-tools/cicd_lint/format_go/enforce_any` | 31.3 | 15.7 | ok | E1 (92s) | — |
| 43 | `internal/apps/identity-authz/server` | 31.3 | 15.2 | ok | T4 (2s) | — |
| 44 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_ps_id_template` | 30.3 | 0.9 | ok | E2 | — |
| 45 | `internal/apps-tools/cicd_lint/lint_fitness/configs_empty_dir` | 30.2 | 0.9 | ok | E2 | — |
| 46 | `internal/apps-tools/cicd_lint/lint_fitness/configs_naming` | 30.1 | 0.9 | ok | E2 | — |
| 47 | `internal/apps/skeleton-template/server` | 30.0 | 10.6 | ok | T4 (13s) | — |
| 48 | `internal/apps-tools/cicd_lint/lint_fitness/cross_service_import_isolation` | 29.7 | 0.8 | ok | E2 | — |
| 49 | `internal/apps-tools/cicd_lint/lint_fitness/compose_tier_override_integrity` | 28.7 | 1.2 | ok | I1 (3s) | D1 (2s) |
| 50 | `internal/apps-tools/cicd_lint/lint_fitness/database_key_uniformity` | 28.7 | 1.8 | ok | I1 (1s) | — |
| 51 | `internal/apps-tools/cicd_lint/lint_fitness/configs_deployments_consistency` | 28.5 | 1.0 | ok | E2 | — |
| 52 | `internal/apps/identity-idp/server` | 28.0 | 11.9 | ok | T4 (5s) | — |
| 53 | `internal/apps/identity-idp/server/apis` | 27.4 | 9.6 | FAIL | D2 (45s) | C1 (9s) |
| 54 | `internal/apps-tools/cicd_lint/lint_fitness/compose_db_naming` | 27.0 | 0.7 | ok | E2 | — |
| 55 | `internal/apps-tools/cicd_lint/lint_fitness/compose_entrypoint_uniformity` | 27.0 | 0.8 | ok | E2 | — |
| 56 | `internal/apps-tools/cicd_lint/lint_fitness/deployment_dir_completeness` | 26.8 | 2.0 | ok | I1 (7s) | — |
| 57 | `internal/apps-tools/cicd_lint/lint_fitness/compose_header_format` | 26.8 | 0.7 | ok | E2 | — |
| 58 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_entry_whitelist` | 25.5 | 0.9 | FAIL | E2 | — |
| 59 | `internal/apps-tools/cicd_lint/lint_fitness/compose_port_formula` | 25.4 | 0.6 | ok | E2 | — |
| 60 | `internal/apps/identity-idp/userauth` | 25.0 | 12.1 | ok | C1 (26s) | D2 (4s) |
| 61 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_main_pattern` | 24.7 | 0.9 | ok | E2 | — |
| 62 | `internal/apps-tools/cicd_lint/lint_fitness/compose_service_names` | 23.8 | 1.4 | ok | I1 (7s) | — |
| 63 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_suite_template` | 23.7 | 0.9 | ok | E2 | — |
| 64 | `internal/apps-tools/cicd_lint/lint_fitness/dockerfile_healthcheck` | 22.9 | 0.8 | ok | E2 | — |
| 65 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_anti_pattern` | 22.7 | 0.9 | ok | E2 | — |
| 66 | `internal/apps-tools/cicd_lint/lint_docs/lint_doc_file_encoding` | 21.6 | 0.9 | ok | E2 | — |
| 67 | `internal/apps-tools/cicd_lint/lint_fitness/dockerfile_labels` | 21.3 | 0.8 | ok | E2 | — |
| 68 | `internal/apps/sm-kms/server/businesslogic` | 21.3 | 11.7 | ok | C2 (4s) | — |
| 69 | `internal/apps-tools/cicd_lint/lint_fitness/cmd_product_template` | 21.0 | 0.9 | ok | E2 | — |
| 70 | `internal/apps/identity-authz/clientauth` | 20.6 | 17.7 | ok | C1 (42s) | C3 (41s), C2 (26s) |
| 71 | `internal/apps-tools/cicd_lint/lint_fitness/domain_layer_isolation` | 20.0 | 0.7 | ok | E2 | — |
| 72 | `internal/apps-framework/service/testing/e2e_infra` | 19.9 | 18.1 | ok | T4 (25s) | E1 (18s) |
| 73 | `internal/apps-framework/service/test_help_barrier` | 19.2 | 15.0 | ok | C2 (2s) | — |
| 74 | `internal/apps-tools/cicd_lint/lint_fitness/duplicate_ps_id_test_func_names` | 18.3 | 1.1 | ok | E2 | — |
| 75 | `internal/apps-tools/cicd_lint/lint_fitness/entity_registry_completeness` | 18.2 | 1.0 | ok | E2 | — |
| 76 | `internal/apps-tools/cicd_lint/lint_fitness/entity_registry_schema` | 18.2 | 0.5 | ok | E2 | — |
| 77 | `internal/apps/identity-rs/server` | 16.4 | 9.3 | ok | T4 (7s) | — |
| 78 | `internal/apps-tools/cicd_lint/lint_fitness/file_size_limits` | 16.2 | 0.9 | ok | E2 | — |
| 79 | `internal/apps-tools/cicd_lint/lint_fitness/fitness_registry_completeness` | 14.6 | 0.5 | ok | E2 | — |
| 80 | `internal/shared/telemetry` | 13.8 | 14.0 | FAIL | T1 (73s) | — |
| 81 | `internal/apps-tools/cicd_lint/lint_go` | 12.9 | 39.5 | ok | I1 (39s) | — |
| 82 | `internal/apps-tools/cicd_lint/lint_fitness/gen_config_initialisms` | 12.4 | 0.5 | ok | E2 | — |
| 83 | `internal/shared/crypto/keygen` | 12.3 | 24.1 | ok | C2 (24s) | — |
| 84 | `internal/apps/identity-rp/server` | 12.0 | 11.6 | ok | T4 (11s) | — |
| 85 | `internal/shared/crypto/jose` | 11.2 | 14.4 | FAIL | C2 (10s) | — |
| 86 | `internal/apps-framework/service/server/repository` | 10.8 | 7.3 | FAIL | D2 (50s) | — |
| 87 | `internal/apps/identity/rotation` | 10.2 | 6.8 | ok | C1 (26s) | — |
| 88 | `internal/apps/identity-spa/server` | 10.0 | 10.5 | ok | T4 (7s) | — |
| 89 | `internal/apps-framework/service/server/repository/orm` | 9.6 | 6.6 | ok | E2 | — |
| 90 | `internal/apps-framework/service/server/realm` | 9.2 | 4.7 | ok | D2 (21s) | C1 (3s) |
| 91 | `internal/apps/identity/issuer` | 8.9 | 9.1 | ok | C2 (38s) | — |
| 92 | `internal/apps-framework/service/server/realms` | 8.3 | 3.2 | ok | C2 (1s) | — |
| 93 | `internal/apps/pki-ca/cli` | 8.0 | — | ok | E2 | — |
| 94 | `internal/apps/identity-rs` | 7.9 | 0.7 | ok | E2 | — |
| 95 | `internal/apps/identity/jobs` | 7.0 | 6.8 | ok | T2 (35s) | T4 (4s) |
| 96 | `internal/apps-tools/cicd_lint/lint_fitness/health_endpoint_presence` | 7.0 | 0.6 | ok | E2 | — |
| 97 | `internal/apps-framework/service/testing/stubs` | 6.7 | 3.8 | ok | E2 | — |
| 98 | `internal/apps/pki-ca/crypto` | 6.7 | — | ok | E2 | — |
| 99 | `internal/apps/identity-rp` | 6.6 | 1.7 | ok | E2 | — |
| 100 | `internal/apps/identity/repository/orm` | 6.5 | 8.7 | ok | D2 (70s) | — |
| 101 | `internal/apps-framework/service/testing/testserver` | 6.4 | 2.2 | ok | E2 | — |
| 102 | `internal/apps/sm-kms/server` | 6.0 | 13.6 | ok | T4 (13s) | — |
| 103 | `internal/apps-framework/service/server/barrier/unsealkeysservice` | 5.9 | 2.0 | ok | E2 | — |
| 104 | `internal/apps/identity-authz` | 5.4 | 0.8 | ok | E2 | — |
| 105 | `internal/apps/identity-idp` | 5.2 | 0.5 | ok | E2 | — |
| 106 | `internal/apps/identity-rp/server/repository` | 5.1 | 0.2 | ok | E2 | — |
| 107 | `internal/shared/crypto/pbkdf2` | 5.0 | 4.9 | ok | C1 (9s) | — |
| 108 | `internal/apps/pki-ca` | 4.6 | — | ok | E2 | — |
| 109 | `internal/apps-framework/service/testing/fixtures` | 4.4 | 1.6 | ok | E2 | — |
| 110 | `internal/apps/identity-spa` | 4.2 | 0.4 | ok | E2 | — |
| 111 | `internal/apps/identity-rs/client` | 4.0 | 0.2 | ok | E2 | — |
| 112 | `internal/apps/sm-kms/server/repository/orm` | 4.0 | 7.6 | ok | D2 (1s) | — |
| 113 | `internal/apps-framework/service/test_help_db` | 3.7 | 2.3 | ok | E2 | — |
| 114 | `internal/apps-framework/service/server/apis` | 3.7 | 5.7 | ok | T4 (3s) | — |
| 115 | `internal/apps-tools/cicd_lint/cmd` | 3.7 | 4.0 | ok | I1 (6s) | — |
| 116 | `internal/apps/pki` | 3.6 | — | ok | E2 | — |
| 117 | `internal/apps/pki-ca/api/handler` | 3.4 | — | FAIL | E2 | — |
| 118 | `internal/apps-tools/cicd_lint/lint_fitness/health_path_completeness` | 3.1 | 1.3 | ok | E2 | — |
| 119 | `internal/apps/identity` | 2.9 | 0.3 | ok | E2 | — |
| 120 | `internal/apps-tools/cicd_lint/lint_docs` | 2.9 | 2.1 | ok | I1 (2s) | — |
| 121 | `internal/apps-tools/cicd_lint/lint_docs/validate_propagation` | 2.7 | 0.1 | ok | E2 | — |
| 122 | `internal/apps/pki-ca/intermediate` | 2.7 | — | ok | E2 | — |
| 123 | `internal/apps-tools/cicd_lint/lint_fitness/tls_minimum_version` | 2.6 | 0.8 | ok | E2 | — |
| 124 | `internal/apps/pki-ca/security` | 2.6 | — | ok | E2 | — |
| 125 | `internal/shared/crypto/password` | 2.5 | 3.5 | ok | C1 (5s) | — |
| 126 | `internal/apps/cryptoutil` | 2.5 | 0.3 | ok | E2 | — |
| 127 | `internal/apps/identity-authz/dpop` | 2.3 | 0.7 | ok | E2 | — |
| 128 | `internal/apps/identity-idp/auth` | 2.3 | 0.7 | ok | E2 | — |
| 129 | `internal/apps-framework/service/test_orch_integration` | 2.2 | 2.3 | ok | E2 | — |
| 130 | `internal/apps/identity-rs/server/apis` | 2.2 | 0.1 | ok | E2 | — |
| 131 | `internal/apps-framework/service/test_help_tls` | 2.1 | 1.2 | ok | E2 | — |
| 132 | `internal/apps/sm-kms/server/repository` | 2.1 | 3.5 | ok | E2 | — |
| 133 | `internal/apps/skeleton` | 2.0 | 0.7 | ok | E2 | — |
| 134 | `internal/apps/identity-rs/server/config` | 2.0 | 0.3 | ok | E2 | — |
| 135 | `internal/apps-framework/service/server/service` | 1.9 | 1.0 | ok | E2 | — |
| 136 | `internal/apps-framework/service/cli` | 1.9 | 1.5 | ok | T4 (4s) | — |
| 137 | `internal/apps-tools/cicd_lint/lint_go/no_unaliased_cryptoutil_imports` | 1.8 | 0.8 | FAIL | E2 | — |
| 138 | `internal/apps/sm-kms/server/jwkservice` | 1.8 | 6.1 | ok | C2 (7s) | — |
| 139 | `internal/apps/identity-rs/server/model` | 1.8 | 0.2 | ok | E2 | — |
| 140 | `internal/apps/identity-authz/e2e` | 1.8 | 0.9 | ok | E2 | — |
| 141 | `internal/apps-tools/cicd_lint/lint_go/magic_aliases` | 1.8 | 2.3 | ok | I1 (2s) | — |
| 142 | `internal/apps/sm-kms/server/handler` | 1.7 | 1.7 | ok | E2 | — |
| 143 | `internal/apps-tools/cicd_lint/lint_go/magic_duplicates` | 1.7 | 2.3 | ok | I1 (2s) | — |
| 144 | `internal/apps-tools/cicd_lint/lint_fitness/migration_numbering` | 1.7 | 1.0 | ok | E2 | — |
| 145 | `internal/apps/pki-ca/server/cmd` | 1.7 | — | ok | E2 | — |
| 146 | `internal/apps-tools/cicd_lint/lint_fitness/no_hardcoded_passwords` | 1.7 | 2.1 | ok | I1 (2s) | — |
| 147 | `internal/apps-tools/cicd_lint/lint_fitness/test_patterns` | 1.7 | 1.9 | ok | I1 (1s) | — |
| 148 | `internal/apps-framework/service/testing/testdb` | 1.6 | — | ok | E2 | — |
| 149 | `internal/apps-framework/service/test_help_api` | 1.6 | 0.4 | ok | E2 | — |
| 150 | `internal/apps-tools/cicd_lint/lint_fitness/no_unit_test_real_db` | 1.6 | 1.4 | ok | E2 | — |
| 151 | `internal/apps-tools/cicd_lint/lint_fitness/no_unit_test_real_server` | 1.6 | 1.4 | ok | E2 | — |
| 152 | `internal/apps/pki-ca/profile/certificate` | 1.5 | — | ok | E2 | — |
| 153 | `internal/apps-framework/service/testing/healthclient` | 1.5 | 0.5 | ok | E2 | — |
| 154 | `internal/apps/pki-ca/profile/subject` | 1.4 | — | ok | E2 | — |
| 155 | `internal/shared/util/files` | 1.4 | 2.1 | FAIL | E2 | — |
| 156 | `internal/apps-framework/service/client` | 1.4 | 1.0 | ok | E2 | — |
| 157 | `internal/shared/crypto/keygenpooltest` | 1.4 | 2.3 | ok | C2 (1s) | — |
| 158 | `internal/apps/skeleton-template/server/apis` | 1.4 | 0.4 | ok | E2 | — |
| 159 | `internal/apps-tools/cicd_lint/lint_fitness/require_framework_naming` | 1.4 | 1.7 | ok | I1 (2s) | — |
| 160 | `internal/apps-tools/cicd_lint/lint_fitness/no_local_closed_db_helper` | 1.3 | 1.2 | ok | E2 | — |
| 161 | `internal/apps/pki-ca/service/issuer` | 1.3 | — | ok | E2 | — |
| 162 | `internal/shared/crypto/certificate` | 1.3 | 1.5 | ok | C3 (1s) | — |
| 163 | `internal/apps-tools/cicd_lint/lint_fitness/magic_constant_location` | 1.3 | 2.5 | ok | I1 (2s) | — |
| 164 | `internal/apps-tools/cicd_lint/lint_fitness/no_postgres_in_non_e2e` | 1.3 | 1.4 | ok | E2 | — |
| 165 | `internal/apps/identity-rs/server/repository` | 1.3 | 0.2 | ok | E2 | — |
| 166 | `internal/apps-framework/service/config` | 1.2 | 0.8 | FAIL | E2 | — |
| 167 | `internal/apps-tools/cicd_lint/lint_go_mod/outdated_deps` | 1.2 | 0.6 | ok | E2 | — |
| 168 | `internal/apps/sm-kms/client` | 1.2 | 2.1 | ok | E2 | — |
| 169 | `internal/apps/identity-spa/client` | 1.2 | 0.2 | ok | E2 | — |
| 170 | `internal/apps-tools/cicd_lint/lint_docs/lint_architecture_links` | 1.2 | 0.1 | ok | E2 | — |
| 171 | `internal/apps-framework/service/server/tenant` | 1.1 | 0.3 | ok | E2 | — |
| 172 | `internal/apps-tools/cicd_lint/lint_docs/check_chunk_verification` | 1.1 | 0.0 | ok | E2 | — |
| 173 | `internal/shared/crypto/tls` | 1.1 | 2.0 | ok | C3 (10s) | — |
| 174 | `internal/apps-tools/cicd_lint/common` | 1.0 | 0.5 | FAIL | E2 | — |

## Appendix E — Full-Suite Speedup Remeasurement (2026-12-03)

The same command, `go test -work -count=1 -json ./...`, was run on Windows with Go 1.27.3 against
the pre-speedup commit (`19644ce5d85ad054da48a42fd40c0e3f550fb993`) and current speedup commit
(`3a97e62036336ba1c1baa556061e5dc5a74f123c`). Each successful run passed all 330 test packages.

| Revision | Successful wall times | Result |
|---|---:|---|
| Pre-speedup | 271.641s, 132.976s | Both passed |
| Post-speedup | 151.742s, 140.740s, 135.582s | All passed |

**Conclusion: an overall improvement is not demonstrated.** Comparing the first baseline run with
the post-speedup runs suggests a 44–50% reduction, but that baseline is an outlier: the successful
baseline repeat took 132.976s, slightly less than every successful post-speedup run (135.582–151.742s).
The baseline's 2.04× run-to-run spread is larger than the apparent difference between revisions.
Windows environmental and scheduling variance therefore prevents attributing the wall-time changes
to the three speedups.

Two additional attempts failed because the configured Go temporary drive ran out of space while
retained `-work` directories accumulated. After removing the exact run-owned directories, the
baseline repeat at 132.976s and post-speedup repeat at 135.582s both passed. Another baseline run
failed when `TestExecRunner/echo` exceeded its 2s child-process deadline; the package passed in an
isolated 4.109s run and in the successful post-speedup full-suite runs, indicating a load-sensitive
test timeout rather than a reproducible baseline failure.

The result is limited to Windows and is not the plan's performance acceptance result. Linux CI
remains the platform of record; run the full suite there and compare under controlled conditions
before claiming an overall speedup.
