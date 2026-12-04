---
name: migration-create
disable-model-invocation: true
description: "Create numbered golang-migrate SQL migration files for cryptoutil services. Use when adding database schema changes to ensure correct version ranges (framework 1001-1999, domain per PS-ID registry), paired up/down files, and cross-DB SQL idioms."
argument-hint: "[NNN description of change]"
---

Create numbered golang-migrate SQL migration files for cryptoutil services.

## Purpose

Use when adding database schema changes. Ensures correct version numbering,
paired up/down files, and proper SQL idioms.

## Version Ranges

| Type | Range | Examples |
|------|-------|---------|
| Template | 1001–1999 | sessions, barrier, realms, tenants (NEVER modify) |
| Domain | Per-PS-ID range in `api/cryptosuite-registry/registry.yaml` | Application-specific tables |

## Key Rules

- ALWAYS create both `.up.sql` and `.down.sql` files
- Filenames: `NNNN_description.up.sql` / `NNNN_description.down.sql`
- Domain migrations MUST use the range assigned to the target PS-ID in `api/cryptosuite-registry/registry.yaml`.
- `.down.sql` must fully reverse `.up.sql` (idempotent rollback)
- Use `IF NOT EXISTS` / `IF EXISTS` for safety
- UUID columns: `TEXT` type (cross-DB: PostgreSQL + SQLite)
- Timestamps: `TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP`

## File Structure

```
internal/apps/PS-ID/server/repository/migrations/
├── 11001_template_items.up.sql
└── 11001_template_items.down.sql
```

The example version numbers and comment headers use `skeleton-template`; always
use the version range and display name assigned to the target PS-ID.

## Template: up.sql

```sql
-- Skeleton Template database schema
CREATE TABLE IF NOT EXISTS template_items (
    id          TEXT        NOT NULL,
    tenant_id   TEXT        NOT NULL,
    created_at  TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);
CREATE INDEX IF NOT EXISTS idx_template_items_tenant ON template_items (tenant_id);
```

## Template: down.sql

```sql
-- Skeleton Template database schema rollback
DROP TABLE IF EXISTS template_items;
```

## Registration in Go

```go
//go:embed migrations/*.sql
var MigrationsFS embed.FS

// In builder:
builder.WithDomainMigrations(repository.MigrationsFS, "migrations")
```

## Config Schema Updates (if applicable)

If the new domain table requires new service configuration keys, also update:
- `configs/PS-ID/` — add the new keys with appropriate defaults
- `deployments/PS-ID/config/{PS-ID}-app-*.yml` — update per-variant overrides if needed
- `validate_schema.go` — update the hardcoded Go schema with the new key definitions

Reference [validate_schema.go](/internal/apps-tools/cicd_lint/lint_deployments/validate_schema.go) for flat kebab-case YAML key naming conventions.
