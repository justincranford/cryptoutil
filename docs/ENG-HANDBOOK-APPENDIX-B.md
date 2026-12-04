
---

## Appendix B: Reference Tables

### B.1 Technology Stack

See [02-02.versions.instructions.md](../.github/instructions/02-02.versions.instructions.md) for the authoritative guidance.

**Languages**: Go (services), Python (utilities), Node (CLI tools)
**Databases**: PostgreSQL 18, SQLite (modernc.org/sqlite, CGO-free)
**Frameworks**: Fiber (HTTP), GORM (ORM), oapi-codegen (OpenAPI)
**Container Base**: Alpine Linux latest (all Dockerfiles, unpinned for security patches)
**Observability**: OpenTelemetry (otel-collector-contrib:latest), Grafana LGTM (grafana/otel-lgtm:latest)
**Security**: FIPS 140-3 approved algorithms, Docker/Kubernetes secrets
**Testing**: testify, gremlins (mutation), Nuclei/ZAP (DAST), Gatling (load)

### B.2 Dependency Matrix

**Core Dependencies**:

- github.com/gofiber/fiber/v3 (HTTP framework)
- gorm.io/gorm (ORM)
- github.com/google/uuid/v7 (UUIDv7)
- go.opentelemetry.io/otel (telemetry)
- github.com/go-jose/go-jose/v4 (JOSE)

**Test Dependencies**: testify, testcontainers-go, httptest

### B.3 Configuration Reference

**Priority Order**: Docker secrets > YAML > CLI parameters (NO env vars for secrets)

**Standard Files**:

- config.yml: Main configuration
- secrets/*.secret: Credentials (chmod 440)

### B.4 Instruction Files

VS Code Copilot automatically discovers instructions in the [`.github/instructions/` directory](../.github/instructions/). Each file owns its guidance; no separate catalog is maintained.

### B.5 Agent Catalog & Handoff Matrix

See [workflow repair](../.github/agents/fix-workflows.agent.md) and [continuous execution](../.github/agents/beast-mode.agent.md) for agent guidance and tool lists.

### B.6 CI/CD Workflow Catalog

| Workflow | Purpose | Dependencies | Duration | Timeout |
|----------|---------|--------------|----------|---------|
| ci-coverage | Test coverage collection, enforce ≥95%/98% | None | 5-6min | 20min |
| ci-mutation | Mutation testing with gremlins | None | 15-20min | 45min |
| ci-race | Race condition detection | None | 10-15min | 20min |
| ci-benchmark | Performance benchmarking | None | 8-15min | 30min |
| ci-quality | Linting and code quality | None | 3-5min | 15min |
| ci-sast | Static security analysis | None | 5-10min | 20min |
| ci-dast | Dynamic security testing | PostgreSQL | 10-20min | 30min |
| ci-e2e | End-to-end integration tests | Docker Compose | 20-40min | 60min |
| ci-load | Load testing with Gatling | Docker Compose | 15-30min | 45min |
| ci-gitleaks | Secret detection | None | 2-3min | 10min |
| release | Automated release workflows | ci-* passing | 5-10min | 30min |

### B.7 Reusable Action Catalog

All reusable actions live in `.github/actions/`. Each action is a composite action with a `README.md` and `action.yml`.

| Action | Description |
|--------|-------------|
| `docker-compose-build` | Build Docker images for Compose services |
| `docker-compose-down` | Stop and remove Docker Compose services |
| `docker-compose-logs` | Retrieve logs from Docker Compose services |
| `docker-compose-up` | Start Docker Compose services |
| `docker-compose-verify` | Verify Docker Compose service health |
| `docker-images-pull` | Parallel Docker image pre-fetching (inputs: `images` newline-separated list) |
| `download-cicd` | Download cicd-lint binary from GitHub Releases |
| `fuzz-test` | Run Go fuzz tests with configurable duration |
| `go-setup` | Go toolchain setup with module cache (replaces manual `actions/setup-go` + cache) |
| `golangci-lint` | golangci-lint v2 execution (wraps `golangci-lint run` with `::group::` output) |
| `security-scan-gitleaks` | Secret detection scan (gitleaks) |
| `security-scan-trivy` | Manual Trivy install + CLI (supports `scan-files` mode for multiple target types) |
| `security-scan-trivy2` | Official `aquasecurity/trivy-action` (simpler, SARIF output to GitHub Security tab) |
| `workflow-job-begin` | Job telemetry start (records job start time, emits OTel span) |
| `workflow-job-end` | Job telemetry end (records duration, emits OTel span with status) |

See `.github/actions/` for the authoritative action catalog and per-action `action.yml` inputs/outputs.

### B.8 Linter Rule Reference

| Linter | Purpose | Enabled | Auto-Fix | Exclusions |
|--------|---------|---------|----------|------------|
| errcheck | Unchecked errors | ✅ | ❌ | Test helpers |
| govet | Suspicious code | ✅ | ❌ | None |
| staticcheck | Static analysis | ✅ | ❌ | Generated code |
| wsl_v5 | Whitespace linting | ✅ | ✅ | None |
| godot | Comment periods | ✅ | ✅ | None |
| gosec | Security issues | ✅ | ❌ | Justified cases |

See `.golangci.yml` for the authoritative linter configuration with all 30+ active linters.
