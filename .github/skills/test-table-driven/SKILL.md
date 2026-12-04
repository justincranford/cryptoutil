---
name: test-table-driven
description: "Generate table-driven Go tests conforming to cryptoutil project standards. Use when writing or reviewing Go tests to ensure correct t.Parallel() usage, UUIDv7 test data, require over assert, proper subtest structure, and TestMain for heavyweight resources."
argument-hint: "[package or function name]"
---

Generate table-driven Go tests conforming to cryptoutil project standards.

## Purpose

Use this skill when writing or reviewing Go tests. Ensures correct patterns:
`t.Parallel()`, `UUIDv7` test data, `require` over `assert`, proper subtests,
and faster, less flaky test setup.

## Key Rules

- `t.Parallel()` MANDATORY on parent and ALL subtests
- Use `googleUuid.NewV7()` for test data IDs (thread-safe, unique, no conflicts)
- `require` package (fail-fast) over `assert` (continue-on-failure)
- Table-driven for ALL multi-case tests (happy path AND sad path)
- TestMain for heavyweight resources (DB, servers, containers) — one per package
- Use exactly one `testmain_test.go` per package; never split into `testmain_*_test.go` variants
- `testmain_test.go` must not use `//go:build` or `// +build` directives
- Prefer Fiber `app.Test()` for handler-only coverage; use real listeners only when lifecycle, TLS, shutdown, or transport behavior is the subject under test
- SQLite DateTime: ALWAYS use `time.Now().UTC()` when comparing timestamps
- For lifecycle tests, use bounded timeouts and preserve the stress mode that exposed the issue (`-shuffle=on`, package-scoped rerun, or parallel execution)
- If a test passes alone but fails in the full package, suspect shared fixture contamination before changing production logic
- Timing: unit tests MUST complete in <15s per package; full suite <180s
- Probability-based execution: use `TestProbAlways=1.0`, `TestProbQuarter=0.25`, and `TestProbTenth=0.1` for expensive algorithm variant tests (RSA sizes, ECDSA curves)

## Template

```go
func TestXxx_Description(t *testing.T) {
t.Parallel()
tests := []struct {
name    string
input   TypeA
want    TypeB
wantErr string
}{
{name: "happy path basic", input: ..., want: ...},
{name: "error case missing field", input: ..., wantErr: "missing X"},
}
for _, tc := range tests {
t.Run(tc.name, func(t *testing.T) {
t.Parallel()
got, err := FunctionUnderTest(tc.input)
if tc.wantErr != "" {
require.ErrorContains(t, err, tc.wantErr)
return
}
require.NoError(t, err)
require.Equal(t, tc.want, got)
})
}
}
```

## Fiber Handler Testing Pattern

**ALWAYS** use Fiber's in-memory testing for HTTP handler tests — never start real listeners:

```go
func TestListMessages_Handler(t *testing.T) {
 t.Parallel()

 app := fiber.New(fiber.Config{DisableStartupMessage: true})
 msgRepo := repository.NewMessageRepository(testDB)
 handler := NewPublicServer(nil, msgRepo, nil, nil, nil)
 app.Get("/browser/api/v1/messages", handler.ListMessages)

 req := httptest.NewRequest("GET", "/browser/api/v1/messages", nil)
 req.Header.Set("X-Tenant-ID", testTenantID.String())

 resp, err := app.Test(req, -1) // in-memory, <1ms, no network binding
 require.NoError(t, err)
 defer resp.Body.Close()

 require.Equal(t, 200, resp.StatusCode)
}
```

Benefits: no port conflicts, no Windows Firewall popups, tests run in <1ms.

Only step up to a real listener when the test is specifically validating listener lifecycle, TLS handshake behavior, graceful shutdown, or another transport-level concern that `app.Test()` cannot exercise.

## TestMain Pattern (heavyweight resources)

Use one untagged `testmain_test.go` file per package so the same TestMain works for both tagged and untagged test runs. For unit and integration tests, use the shared in-memory SQLite helpers rather than PostgreSQL containers.

```go
var (
testDB *gorm.DB
)

func TestMain(m *testing.M) {
var cleanup func() error
var err error

testDB, cleanup, err = test_help_db.NewInMemorySQLiteDBForTestMain()
if err != nil {
    panic(err)
}

exitCode := m.Run()
if cleanupErr := cleanup(); cleanupErr != nil {
    log.Printf("failed to close test database: %v", cleanupErr)
    exitCode = 1
}
os.Exit(exitCode)
}
```

## Suite Flake Triage

When a failure appears only in the full suite, keep the validation narrow but preserve the conditions that exposed it:

```bash
# Isolated: does it pass alone?
go test -run TestName ./path/to/pkg

# Full package: does it fail with neighboring tests?
go test -shuffle=on ./path/to/pkg
```

If the test passes alone and fails in the package, inspect shared fixtures, `t.Cleanup()` ordering, and shared SQLite state before changing product code.

## Error Path Testing via Function-Param Injection

**MANDATORY**: Use function-parameter injection (struct fields or fn params), NOT package-level `var xxxFn`. Tests that use struct fields are parallel-safe.

```go
// Struct method error path test
func TestDoSomething_EncryptError(t *testing.T) {
 t.Parallel()
 sm := setupSessionManager(t)
 sm.encryptBytesFn = func(_ []joseJwk.Key, _ []byte) (*joseJwe.Message, []byte, error) {
  return nil, nil, fmt.Errorf("injected encrypt error")
 }
 _, err := sm.DoSomething(ctx, input)
 require.ErrorContains(t, err, "injected encrypt error")
}
```

## Shared Test Helpers

Use `test_help_db.NewInMemorySQLiteDB(t)` for unit tests and its
`NewInMemorySQLiteDBForTestMain()` variant in `TestMain`. Use current helpers
from `test_help_bootstrap`, `test_help_tls`, and `test_orch_integration` when
needed; avoid the deprecated `apps-framework/service/testing/` helpers.
