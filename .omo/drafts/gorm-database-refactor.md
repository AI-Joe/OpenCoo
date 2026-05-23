# Draft: GORM Database Refactor

## Requirements (confirmed)
- Rewrite database interactions in GORM.
- Use GORM structs instead of plain SQL.
- Use AutoMigrate instead of handwritten migrations.
- Data reset is acceptable; no preservation/backfill requirement.
- Service call sites may change for idiomatic GORM usage.
- Replace the migration CLI with AutoMigrate/status behavior.

## Technical Decisions
- Use a reset-friendly GORM conversion: no backward-compatible SQL migration path is required.
- Allow service-layer changes where GORM associations/transactions make the code simpler or safer.
- Replace `cmd/migrate up/down/version` semantics with AutoMigrate-oriented commands/status rather than preserving handwritten SQL migration behavior.
- Use tests-after with targeted integration coverage: preserve fast `go test ./...` gate, add required Postgres-backed GORM/AutoMigrate acceptance command, and update QA/final-check docs/scripts.
- Prefer GORM app code and AutoMigrate because data reset is acceptable; explicitly document that destructive production schema evolution is out of scope for this slice.
- Script scope default: app-owned database mutation/verification paths should move to Go/GORM where practical; `pg_dump`/`psql` backup and restore remain operational database-administration scripts, because GORM is not a backup/restore tool.
- Reset semantics: provide guarded reset behavior for local/dev/test only; production reset must require an explicit environment guard.
- Preserve table names through explicit `TableName()` methods and schema fidelity assertions.
- Preserve outbox concurrency semantics with GORM locking clauses or documented raw SQL only for `FOR UPDATE SKIP LOCKED`, with a Postgres concurrency test.
- Avoid GORM soft deletes unless matching current explicit `deleted_at` behavior for clips.

## Research Findings
- SDD framework check: no `openspec/` or `.specify/` specs found.
- Database layer: primary DB access is concentrated in `internal/repository/*` with `*sql.DB` and manual scanners; worker-specific SQL also exists in `internal/notifications/outbox.go`; API and migration CLI wire `sql.Open("pgx")` and `repository.NewMigrator(...).Up()`.
- Migrations: SQL files under `internal/repository/migrations`; version expectations are already stale in `repository_test.go`, and reset is acceptable, so plan can remove SQL migrator/files and replace with GORM AutoMigrate.
- Service interfaces: processing, feedback, tokens, server, and notifications consume repository-shaped interfaces; user allows call-site changes, so plan can consolidate repository APIs where useful.
- Test impact: `go test ./...`, `go test -count=1 ./...`, `go install ./...`, and `./scripts/final-check.sh` currently pass, but Postgres/MinIO integration tests skip without env/Docker.
- Test impact: repository integration test currently opens `sql.Open("pgx")`, runs migrator up/down/version, and expects version `2`; it must be rewritten around GORM AutoMigrate and schema assertions.
- GORM guidance: use `gorm.io/driver/postgres`, explicit UUID tags/defaults, `db.WithContext(ctx)`, `db.Transaction(...)` for multi-step writes, datatypes/custom types for JSONB/arrays, and real Postgres integration tests.
- GORM guidance: official docs warn AutoMigrate is additive/limited; because user chose reset acceptable, plan will use AutoMigrate and remove versioned SQL migrations for this slice while documenting the tradeoff.
- Metis: major risks are AutoMigrate false confidence, GORM zero-value update semantics, table naming drift, UUID extension handling, JSONB/array handling, outbox locking regression, stale migration tests, and hidden SQL in scripts.
- Metis: acceptance must include real Postgres AutoMigrate tests, outbox concurrent-claim tests, zero-value/null/UUID/JSONB/array tests, no `database/sql` ownership in production repositories, and no user/manual verification.

## Open Questions
- Pending: exact package layout and task sequence after codebase/test exploration completes.

## Scope Boundaries
- INCLUDE: GORM model structs, PostgreSQL/GORM wiring, AutoMigrate startup/command path, repository rewrites, test updates, QA scripts/docs updates.
- EXCLUDE: Product behavior changes, new entities, alternate databases, non-Postgres deployment changes unless required for GORM wiring.
- EXCLUDE: Data preservation/backfill from the existing plain-SQL schema.
- EXCLUDE: Replacing `pg_dump`/`psql` as the backup/restore mechanism; include docs explaining why those operational scripts are intentionally retained.
