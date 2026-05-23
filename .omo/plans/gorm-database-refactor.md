# GORM Database Refactor

## TL;DR
> **Summary**: Replace application-owned `database/sql` repositories and handwritten SQL migrations with GORM models, GORM repositories, and AutoMigrate-driven setup while preserving product behavior. Data reset is acceptable, so no data-preservation/backfill path is required.
> **Deliverables**:
> - GORM/Postgres connection layer, model structs, AutoMigrate runner, and reset/status migration CLI.
> - Rewritten repository layer and affected service/server call sites using `*gorm.DB`, `WithContext`, transactions, explicit table names, and Postgres-specific types.
> - Real Postgres integration tests for AutoMigrate, schema fidelity, zero-value updates, UUIDs, JSONB/arrays, token atomicity, and outbox locking.
> - Docs/scripts updated to reflect AutoMigrate and intentionally retained operational `pg_dump`/`psql` backup/restore behavior.
> **Effort**: Large
> **Parallel**: YES - 2 implementation waves + final verification wave
> **Critical Path**: Task 1 → Task 2 → Task 3 → Tasks 4-6 → Task 7 → Tasks 8-9 → Task 10 → Final Verification

## Context

### Original Request
- “create a new plan, we want to rewrite the database interactions in gorm - we want to use gorm structs instead of plain sql. We want to use automigrate instead of writing migrations.”

### Interview Summary
- Data reset is acceptable; no preservation/backfill or backward-compatible migration path is required.
- Service call sites may change for idiomatic GORM usage.
- Existing migration CLI should be replaced with AutoMigrate/status behavior.
- Test strategy default: tests-after, with required real Postgres integration tests in addition to the existing fast `go test ./...` gate.
- Backup/restore shell scripts may continue using `pg_dump`/`psql` as operational database administration tools; app-owned DB mutations and schema setup should move to GORM where practical.

### Metis Review (gaps addressed)
- Explicitly defined script scope: app-owned DB mutation/check paths move to GORM; backup/restore stay operational SQL and are documented as intentionally retained.
- Reset behavior is local/dev/test only and must require an explicit environment guard.
- Table naming must be explicit through `TableName()` methods to avoid GORM pluralization drift.
- UUID generation, JSONB/array handling, zero-value update semantics, nullable fields, timestamps, and associations require tests.
- Outbox concurrency semantics must preserve `FOR UPDATE SKIP LOCKED` behavior through GORM locking clauses or a documented minimal raw SQL exception.
- AutoMigrate is acceptable only because the user confirmed reset is acceptable; plan must document tradeoffs and avoid implying production-grade destructive migration management.

## Work Objectives

### Core Objective
Convert application-owned database interactions from plain SQL/manual scanners/handwritten migrations to GORM structs, GORM repositories, and AutoMigrate setup without changing product behavior.

### Deliverables
- `go.mod`/`go.sum` updated with `gorm.io/gorm`, `gorm.io/driver/postgres`, and type helpers as needed.
- New/updated repository package using `*gorm.DB` and explicit models for current tables.
- AutoMigrate runner used by API startup and `cmd/migrate` replacement commands.
- Old SQL migrator removed from production startup and replaced in tests/docs.
- App-owned repository/service DB interactions rewritten to GORM.
- Real Postgres integration acceptance path added and documented.
- Final checks remain `go test ./...`, `go install ./...`, `./scripts/final-check.sh`, plus a required GORM/Postgres integration command.

### Definition of Done (verifiable conditions with commands)
- `go test -count=1 ./...` exits `0`.
- `go install ./...` exits `0`; do not use `go build` as the primary build verification.
- `./scripts/final-check.sh` exits `0`.
- `BIMP_TEST_POSTGRES_DSN="postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable" go test -count=1 -v ./internal/repository` exits `0` against a clean Postgres database after `scripts/local-dev.sh start`.
- API startup against a clean Postgres database creates all required tables/indexes/constraints through AutoMigrate and serves `/healthz`.
- `cmd/migrate status`, `cmd/migrate automigrate`, and guarded `cmd/migrate reset` have executable tests or integration checks.
- Searches confirm no production repository ownership imports `database/sql` except documented operational/admin boundaries.

### Must Have
- GORM structs with explicit table names and column tags for all current entities: infants, caregivers, clips, uploads, token_records, analyses, alerts, notifications, feedback, outbox_events, reminders.
- AutoMigrate creates a fresh reset database schema.
- `cmd/api/main.go` uses GORM open + AutoMigrate instead of `sql.Open` + SQL migrator.
- `cmd/migrate` is repurposed to AutoMigrate/status/reset behavior.
- Outbox worker preserves non-duplicate claim semantics.
- Token `MarkUsed` remains atomic and concurrency-safe.
- Zero-value/nullable update behavior matches current domain behavior.

### Must NOT Have
- No product behavior changes, new entities, new UI, or new notification semantics.
- No data backfill/preservation implementation.
- No SQLite-only acceptance for Postgres-specific behavior.
- No reliance on GORM soft delete unless matching existing explicit `clips.deleted_at` behavior.
- No accidental table renames from GORM naming conventions.
- No hidden removal of backup/restore functionality.

### Implementation Decisions (fixed; executor must not re-decide)
- UUID strategy: preserve database-generated UUIDs. Before any AutoMigrate call, execute `CREATE EXTENSION IF NOT EXISTS pgcrypto` through the GORM connection, then model IDs with `type:uuid;default:gen_random_uuid();primaryKey`. Do not switch to application-generated UUIDs.
- Environment guard strategy: destructive reset requires both `BIMP_ALLOW_SCHEMA_RESET=true` and `BIMP_ENV` set to one of `local`, `development`, or `test`; reset must refuse when `BIMP_ENV=production`, even if the allow flag is true.
- Model type mapping: UUID primary keys use `github.com/google/uuid.UUID`; nullable UUID FKs use `*uuid.UUID`; timestamps use `time.Time` or `*time.Time`; `date_of_birth` uses `*time.Time` with `gorm:"type:date"`; nullable text uses `*string`; required/default text uses `string`; `size_bytes` uses `*int64`; integer counters use `int`; float confidence uses `*float64`; booleans with DB defaults use `bool`; `analyses.labels` uses `github.com/lib/pq.StringArray` with `gorm:"type:text[]"`; `outbox_events.payload` uses `gorm.io/datatypes.JSON` with `gorm:"type:jsonb"`.
- Not-found compatibility: where current call sites/tests use `errors.Is(err, sql.ErrNoRows)`, GORM `ErrRecordNotFound` and zero-row update cases must be converted to `sql.ErrNoRows` until a separate future refactor removes that compatibility need.
- Transaction boundaries: wrap token creation + upload row update in one GORM transaction; wrap analysis + alert + notification/outbox row creation in one GORM transaction; wrap feedback row creation + alert/reminder mutation in one GORM transaction. Do not include MinIO/object-storage network calls inside DB transactions.
- Retention path: replace the database-query/mutation portions of `scripts/retention.sh` with a new Go/GORM command `cmd/retention`; the shell script may remain only as an operational wrapper that invokes the Go command and any object-store cleanup, with no inline `psql` queries.

## Verification Strategy
> ZERO HUMAN INTERVENTION - all verification is agent-executed.
- Test decision: tests-after with mandatory Postgres-backed integration acceptance.
- QA policy: Every task has agent-executed happy and failure scenarios.
- Evidence: `.omo/evidence/task-{N}-{slug}.{ext}`.
- Build command policy: use `go install ./...`, not `go build`.
- Browser policy: no Playwright-required UI changes; if upload/review pages are affected by persistence wiring, use existing QA scripts rather than manual browser inspection.

## Execution Strategy

### Parallel Execution Waves
> Target: 5-8 tasks per wave. <3 per wave (except final) = under-splitting.
> Extract shared dependencies as Wave-1 tasks for max parallelism.

Wave 1: Tasks 1-5 — GORM foundation, models, AutoMigrate CLI/startup, core repositories.
Wave 2: Tasks 6-10 — outbox, service call sites, operational scripts/docs, integration tests, cleanup.

### Dependency Matrix
- Task 1 blocks Tasks 2-10.
- Task 2 blocks Tasks 3-10.
- Task 3 blocks Tasks 4-10.
- Task 4 blocks Tasks 7, 9, 10.
- Task 5 blocks Tasks 7, 9, 10.
- Task 6 blocks Tasks 7, 9, 10.
- Task 7 blocks Tasks 8, 9, 10.
- Task 8 blocks Task 10.
- Task 9 blocks Task 10.
- Task 10 blocks Final Verification.

### Agent Dispatch Summary
- Wave 1 → 5 tasks → `unspecified-high`, `deep`
- Wave 2 → 5 tasks → `unspecified-high`, `deep`

## TODOs
> Implementation + Test = ONE task. Never separate.
> EVERY task MUST have: Agent Profile + Parallelization + QA Scenarios.

- [ ] 1. Add GORM dependencies, DB adapter, and AutoMigrate runner skeleton

  **What to do**: Add GORM dependencies and create the central GORM DB/opening layer. Introduce a package-level function for opening Postgres with `gorm.io/driver/postgres`, context-aware health checks, logger configuration that does not expose secrets, and an AutoMigrate runner stub that accepts a model list. The runner must execute `CREATE EXTENSION IF NOT EXISTS pgcrypto` before calling `AutoMigrate(...)`, even when the model list is empty. Keep existing SQL repositories untouched in this task except where required for compile-time coexistence.
  **Must NOT do**: Do not rewrite repositories yet. Do not remove SQL migrations yet. Do not change product behavior.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: foundational dependency and connection setup affects all later tasks.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - no browser surface.

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: Tasks 2-10 | Blocked By: none

  **References**:
  - Current startup: `cmd/api/main.go` - `sql.Open("pgx")`, `db.PingContext`, SQL migrator, repository wiring.
  - Current config: `internal/config/config.go` - `BIMP_POSTGRES_DSN` and redacted summary behavior.
  - GORM docs: https://gorm.io/docs/connecting_to_the_database.html - Postgres driver setup.
  - GORM docs: https://gorm.io/docs/context.html - `WithContext` guidance.

  **Acceptance Criteria**:
  - [ ] `go test -count=1 ./...` exits `0`.
  - [ ] `go install ./...` exits `0`.
  - [ ] New GORM opener accepts existing `BIMP_POSTGRES_DSN` without logging it.
  - [ ] New AutoMigrate runner compiles, is callable from tests with an empty model list, and executes the pgcrypto extension pre-step.

  **QA Scenarios**:
  ```
  Scenario: GORM dependency and opener compile
    Tool: Bash
    Steps: Run `go test -count=1 ./...` and `go install ./...`.
    Expected: Both commands exit 0; no secret DSN is printed.
    Evidence: .omo/evidence/task-1-gorm-opener.txt

  Scenario: Missing DSN fails safely
    Tool: Bash
    Steps: Run `BIMP_POSTGRES_DSN= go test -count=1 -v ./internal/repository -run TestGormOpenRejectsEmptyDSN`.
    Expected: Error names missing/invalid DSN without printing secret values.
    Evidence: .omo/evidence/task-1-gorm-opener-error.txt
  ```

  **Commit**: NO | Message: `chore(db): add gorm postgres foundation` | Files: [`go.mod`, `go.sum`, `internal/repository/*`, `internal/config/*`]

- [ ] 2. Define GORM models matching the current schema exactly

  **What to do**: Create explicit GORM model structs for every current table with `TableName()` methods, UUID primary keys, DB defaults, nullable pointer fields, indexes, uniqueness, JSONB payloads, text-array labels, timestamps, foreign keys, and explicit column names. Use the fixed model type mapping from “Implementation Decisions”: `uuid.UUID` IDs, `*uuid.UUID` nullable FKs, `time.Time`/`*time.Time` timestamps, `*time.Time` with `type:date` for `date_of_birth`, `pq.StringArray` for `TEXT[]`, and `datatypes.JSON` for JSONB. Include schema fidelity tests that inspect GORM metadata and AutoMigrate output on clean Postgres.
  **Must NOT do**: Do not use `gorm.Model` if it introduces unwanted `deleted_at` or field names. Do not rely on implicit table names.

  **Recommended Agent Profile**:
  - Category: `deep` - Reason: schema fidelity has many edge cases and drives all repository correctness.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - model/schema task only.

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: Tasks 3-10 | Blocked By: Task 1

  **References**:
  - Existing schema: `internal/repository/migrations/001_initial_schema.up.sql`, `002_token_records.up.sql`, `004_outbox_error_message.up.sql`.
  - Existing domain structs: `internal/domain/*.go`.
  - Existing scanners: `internal/repository/helpers.go`, `internal/repository/analysis.go`, `internal/repository/outbox.go`.
  - GORM docs: https://gorm.io/docs/models.html - model tags.
  - GORM datatypes: https://github.com/go-gorm/datatypes - JSON/UUID helpers.

  **Acceptance Criteria**:
  - [ ] AutoMigrate on a clean Postgres database creates all required tables.
  - [ ] Clean Postgres setup confirms `pgcrypto` exists and inserting rows without explicit IDs produces non-zero UUIDs through `gen_random_uuid()`.
  - [ ] Schema assertions verify table names, UUID PKs, unique `caregivers.handle_hash`, unique `clips.object_key`, unique `token_records.hash`, JSONB outbox payload, text-array analysis labels, nullable FK fields, and `outbox_events.error_message`.
  - [ ] Tests prove `clips.deleted_at` behavior is explicit and not accidental GORM soft delete.

  **QA Scenarios**:
  ```
  Scenario: Clean schema AutoMigrate
    Tool: Bash
    Steps: Start Postgres with `scripts/local-dev.sh start`; run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -v ./internal/repository -run TestGormAutoMigrateSchema`.
    Expected: Test exits 0 and asserts all required tables/columns/indexes exist.
    Evidence: .omo/evidence/task-2-automigrate-schema.txt

  Scenario: UUID extension and type fidelity
    Tool: Bash
    Steps: Run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -v ./internal/repository -run 'TestGormUUIDDefaults|TestGormSchemaFidelity'`.
    Expected: Tests confirm pgcrypto exists, DB-generated UUIDs are non-zero, JSONB/text-array fields have expected Postgres types, and current implementation passes.
    Evidence: .omo/evidence/task-2-schema-fidelity.txt
  ```

  **Commit**: NO | Message: `feat(db): add gorm models` | Files: [`internal/repository/*`, `internal/domain/*` if needed]

- [ ] 3. Replace handwritten migration system with AutoMigrate startup and guarded CLI commands

  **What to do**: Replace `repository.NewMigrator(...).Up()` in API startup with GORM open + AutoMigrate. Replace `cmd/migrate` behavior with explicit commands: `status`, `automigrate`, and guarded `reset`. `reset` must require both `BIMP_ALLOW_SCHEMA_RESET=true` and `BIMP_ENV` equal to `local`, `development`, or `test`; it must refuse when `BIMP_ENV` is missing, unknown, or `production`, even if the allow flag is true. Legacy `up`, `down`, and `version` should return clear unsupported guidance or be removed from usage. Remove migration-version assumptions from tests.
  **Must NOT do**: Do not implement data preservation/backfill. Do not make destructive reset possible without both reset guards.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: startup and CLI behavior affects deployability.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - CLI/server wiring only.

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: Tasks 4-10 | Blocked By: Tasks 1-2

  **References**:
  - API startup: `cmd/api/main.go`.
  - CLI: `cmd/migrate/main.go`.
  - Migrator: `internal/repository/migrate.go`.
  - Tests: `internal/repository/repository_test.go`.
  - GORM docs: https://gorm.io/docs/migration.html - AutoMigrate behavior and limitations.

  **Acceptance Criteria**:
  - [ ] `cmd/api` no longer calls the SQL migrator in startup.
  - [ ] `cmd/migrate status` reports whether required tables are present.
  - [ ] `cmd/migrate automigrate` runs AutoMigrate and exits 0 on clean Postgres.
  - [ ] `cmd/migrate reset` refuses without `BIMP_ALLOW_SCHEMA_RESET=true`, refuses without `BIMP_ENV`, refuses with `BIMP_ENV=production`, and succeeds only with `BIMP_ALLOW_SCHEMA_RESET=true BIMP_ENV=local|development|test`.
  - [ ] Tests no longer assert SQL migration version numbers.

  **QA Scenarios**:
  ```
  Scenario: CLI AutoMigrate lifecycle
    Tool: Bash
    Steps: Run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -v ./cmd/migrate ./internal/repository -run 'TestMigrateCLIStatus|TestMigrateCLIAutoMigrate|TestGormAutoMigrateSchema'`.
    Expected: Status, automigrate, and guarded reset behavior pass; legacy migration version assumptions are gone.
    Evidence: .omo/evidence/task-3-cli-automigrate.txt

  Scenario: Destructive reset guard
    Tool: Bash
    Steps: Run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -v ./cmd/migrate -run 'TestMigrateCLIResetRequiresAllowFlag|TestMigrateCLIResetRejectsMissingEnv|TestMigrateCLIResetRejectsProductionEnv|TestMigrateCLIResetAllowsLocalEnv'`.
    Expected: Reset exits non-zero and leaves tables intact without both guards; `BIMP_ENV=production` is rejected even with the allow flag; local/test reset path passes.
    Evidence: .omo/evidence/task-3-reset-guard.txt
  ```

  **Commit**: NO | Message: `feat(db): replace migrations with automigrate` | Files: [`cmd/api/main.go`, `cmd/migrate/main.go`, `internal/repository/migrate.go`, `internal/repository/migrations/*`, tests]

- [ ] 4. Rewrite core entity repositories with GORM

  **What to do**: Rewrite infant, caregiver, clip, upload, and analysis repository implementations to use `*gorm.DB`. Preserve public behavior or intentionally update service call sites where simpler. Use `db.WithContext(ctx)` for every operation, explicit update maps for zero-value fields, and error mapping to `sql.ErrNoRows`-compatible or new sentinel errors where call sites depend on not-found behavior.
  **Must NOT do**: Do not introduce N+1 association behavior or implicit soft deletes. Do not drop object storage behavior.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: broad repository rewrite with nullable fields and arrays.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - persistence-only task.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 7,9,10 | Blocked By: Task 3

  **References**:
  - Repositories: `internal/repository/infant.go`, `caregiver.go`, `clip.go`, `upload.go`, `analysis.go`.
  - Service users: `internal/server/upload.go`, `internal/server/review.go`, `internal/processing/service.go`, `internal/feedback/handlers.go`.

  **Acceptance Criteria**:
  - [ ] Core repositories compile with GORM and no longer own `*sql.DB`.
  - [ ] CRUD tests cover create/get/list/update/delete for all five entities.
  - [ ] Tests prove nullable fields can be set, cleared, and read back correctly.
  - [ ] Tests prove zero-value updates do not get silently skipped when existing behavior expects update.

  **QA Scenarios**:
  ```
  Scenario: Core repository CRUD on Postgres
    Tool: Bash
    Steps: Run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -v ./internal/repository -run TestGormCoreRepositories`.
    Expected: CRUD, nullable, array, zero-value, and unique constraint assertions pass.
    Evidence: .omo/evidence/task-4-core-repos.txt

  Scenario: Not-found behavior preserved
    Tool: Bash
    Steps: Run repository tests for missing IDs across core repos.
    Expected: Call sites receive the expected not-found behavior and no panics.
    Evidence: .omo/evidence/task-4-not-found.txt
  ```

  **Commit**: NO | Message: `refactor(db): rewrite core repositories with gorm` | Files: [`internal/repository/*`, `internal/server/*`, `internal/processing/*`, tests]

- [ ] 5. Rewrite stateful repositories with GORM and preserve atomic semantics

  **What to do**: Rewrite alert, feedback, reminder, notification, token, and generic outbox repositories with GORM. Preserve atomic `TokenRepository.MarkUsed` behavior, alert `Acknowledge`/`Reject`/`Snooze` rows-affected checks, feedback/reminder CRUD behavior, and outbox payload persistence. Use explicit update maps and `RowsAffected` checks.
  **Must NOT do**: Do not weaken token single-use guarantees. Do not log or persist sensitive token values.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: state transitions and security-sensitive token behavior.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - backend persistence only.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 7,9,10 | Blocked By: Task 3

  **References**:
  - Repositories: `internal/repository/alert.go`, `feedback.go`, `reminder.go`, `notification.go`, `token.go`, `outbox.go`.
  - Token service: `internal/tokens/service.go`.
  - Feedback handlers: `internal/feedback/handlers.go`.

  **Acceptance Criteria**:
  - [ ] Token hash lookup, expiry, single-use `MarkUsed`, and `DeleteExpired` pass DB-backed tests.
  - [ ] Alert state transitions return an error when zero rows are affected.
  - [ ] Feedback/reminder CRUD behavior remains unchanged.
  - [ ] Generic outbox JSONB payload round-trips as valid JSONB.

  **QA Scenarios**:
  ```
  Scenario: Token atomic single-use
    Tool: Bash
    Steps: Run `go test -count=1 -v ./internal/tokens ./internal/repository -run 'Token|GormStateful'` with Postgres DSN for repository tests.
    Expected: Reusing an upload token fails; concurrent mark-used attempts produce exactly one success.
    Evidence: .omo/evidence/task-5-token-atomic.txt

  Scenario: Alert rows-affected behavior
    Tool: Bash
    Steps: Run alert repository tests for acknowledge/reject/snooze on missing IDs.
    Expected: Missing IDs return not-found/zero-row errors; valid IDs mutate exactly one row.
    Evidence: .omo/evidence/task-5-alert-state.txt
  ```

  **Commit**: NO | Message: `refactor(db): rewrite stateful repositories with gorm` | Files: [`internal/repository/*`, `internal/tokens/*`, `internal/feedback/*`, tests]

- [ ] 6. Rewrite notifications outbox worker repository with GORM while preserving lock semantics

  **What to do**: Rewrite `internal/notifications/outbox.go` around `*gorm.DB` while preserving `ClaimPending` transaction, due filtering, stable ordering, `FOR UPDATE SKIP LOCKED` behavior, `processing` transition, error-message redaction, and `RowsAffected` checks. Use GORM clauses for locking if they produce the correct SQL; retain a minimal documented raw SQL fragment only if necessary for exact Postgres locking semantics.
  **Must NOT do**: Do not regress duplicate-delivery protection. Do not remove `error_message` handling.

  **Recommended Agent Profile**:
  - Category: `deep` - Reason: concurrent locking semantics are high-risk.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - worker/backend only.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 7,9,10 | Blocked By: Tasks 2-3

  **References**:
  - Worker repository: `internal/notifications/outbox.go`.
  - Worker: `internal/notifications/worker.go`.
  - Tests: `internal/notifications/worker_test.go`.
  - GORM docs: https://gorm.io/docs/advanced_query.html - locking clauses.

  **Acceptance Criteria**:
  - [ ] `ClaimPending` uses a transaction and prevents duplicate claims across concurrent workers.
  - [ ] `MarkDelivered`, `MarkFailed`, and `ScheduleRetry` return errors on zero rows affected.
  - [ ] Tests prove two concurrent claimers cannot claim the same event.
  - [ ] `go test -race ./internal/notifications` exits `0`.

  **QA Scenarios**:
  ```
  Scenario: Concurrent claim isolation
    Tool: Bash
    Steps: Run `BIMP_TEST_POSTGRES_DSN=postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable go test -count=1 -race -v ./internal/notifications -run TestGormOutboxClaimPendingConcurrentWorkers`.
    Expected: Exactly one claimer receives the event; the other receives none; no duplicate delivery occurs.
    Evidence: .omo/evidence/task-6-outbox-locking.txt

  Scenario: Worker persistence failure surfaced
    Tool: Bash
    Steps: Run `go test -count=1 -v ./internal/notifications -run 'TestWorkerMarkDeliveredError|TestWorkerMarkFailedError|TestWorkerScheduleRetryError'`.
    Expected: Errors are logged/returned according to implementation contract and not silently discarded.
    Evidence: .omo/evidence/task-6-worker-errors.txt
  ```

  **Commit**: NO | Message: `refactor(notifications): use gorm outbox locking` | Files: [`internal/notifications/*`, tests]

- [ ] 7. Update services, server, and app wiring for idiomatic GORM transactions

  **What to do**: Update `cmd/api/main.go`, `internal/server`, `internal/processing`, `internal/feedback`, `internal/tokens`, and repository constructors to use GORM-backed dependencies. Where multi-step writes should be atomic, use `db.WithContext(ctx).Transaction(...)`. At minimum evaluate and either wrap or explicitly preserve current partial-write behavior for upload processing, token creation + upload update, feedback command mutation, and outbox creation.
  **Must NOT do**: Do not change user-facing API responses, alert copy, command grammar, auth behavior, token scopes, or upload/review URL semantics.

  **Recommended Agent Profile**:
  - Category: `deep` - Reason: cross-service behavior preservation and transaction boundaries.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - no visual changes; use HTTP/Go tests.

  **Parallelization**: Can Parallel: NO | Wave 2 | Blocks: Tasks 8-10 | Blocked By: Tasks 4-6

  **References**:
  - App wiring: `cmd/api/main.go`.
  - Server: `internal/server/server.go`, `upload.go`, `review.go`.
  - Processing: `internal/processing/service.go`.
  - Feedback: `internal/feedback/handlers.go`.
  - Tokens: `internal/tokens/service.go`.
  - GORM docs: https://gorm.io/docs/transactions.html.

  **Acceptance Criteria**:
  - [ ] API startup uses GORM DB and AutoMigrate; no SQL migrator call remains.
  - [ ] Upload → clip → processing → analysis → alert → outbox path passes tests with real GORM repositories.
  - [ ] Feedback commands still update alert/reminder state as before.
  - [ ] Token creation and upload row update cannot leave a token without a usable upload link, or the current failure behavior is explicitly tested and documented.

  **QA Scenarios**:
  ```
  Scenario: Full GORM-backed upload processing path
    Tool: Bash
    Steps: Run integration test creating upload token, uploading fixture metadata, processing stub inference, and asserting analysis/alert/outbox rows.
    Expected: Rows are persisted through GORM and product behavior matches previous tests.
    Evidence: .omo/evidence/task-7-processing-gorm.txt

  Scenario: Feedback state mutation preserved
    Tool: Bash
    Steps: Run feedback tests for DONE, NO, SNOOZE with GORM repositories.
    Expected: Alert/reminder/feedback rows mutate exactly as before.
    Evidence: .omo/evidence/task-7-feedback-gorm.txt
  ```

  **Commit**: NO | Message: `refactor(app): wire services through gorm` | Files: [`cmd/api/main.go`, `internal/server/*`, `internal/processing/*`, `internal/feedback/*`, `internal/tokens/*`]

- [ ] 8. Update operational scripts, final checks, and documentation for AutoMigrate boundaries

  **What to do**: Update docs and scripts to reflect AutoMigrate. Retain `backup.sh`/`restore.sh` using `pg_dump`/`psql` and document why they are operational admin tools outside GORM. Replace retention SQL with a Go/GORM command if feasible; otherwise explicitly document retained SQL as operational and add a separate acceptance exception. Update `scripts/final-check.sh`, `scripts/local-dev.sh`, and `docs/runbook.md` to include the Postgres-backed AutoMigrate integration command and new `cmd/migrate` commands.
  **Must NOT do**: Do not remove backup/restore capability. Do not make final checks require manual input.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: scripts/docs govern executable acceptance.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - shell/docs task.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Task 10 | Blocked By: Task 7

  **References**:
  - Scripts: `scripts/final-check.sh`, `scripts/local-dev.sh`, `scripts/backup.sh`, `scripts/restore.sh`, `scripts/retention.sh`, `scripts/qa/*.sh`.
  - Docs: `docs/runbook.md`, `.env.example`.
  - Config: `docker-compose.yml`.

  **Acceptance Criteria**:
  - [ ] `bash -n scripts/final-check.sh scripts/local-dev.sh scripts/backup.sh scripts/restore.sh scripts/retention.sh scripts/qa/e2e-local.sh scripts/qa/failure-suite.sh` exits `0`.
  - [ ] Runbook documents AutoMigrate startup, `cmd/migrate status/automigrate/reset`, reset guard, and Postgres integration test command.
  - [ ] Backup/restore docs explicitly state `pg_dump`/`psql` are retained operational tools, not app repository interactions.
  - [ ] Final-check includes or clearly points to the GORM/Postgres integration gate.

  **QA Scenarios**:
  ```
  Scenario: Script syntax and docs references
    Tool: Bash
    Steps: Run `bash -n` on all scripts and grep runbook for AutoMigrate/status/reset/integration command.
    Expected: Scripts parse; docs contain exact executable commands.
    Evidence: .omo/evidence/task-8-scripts-docs.txt

  Scenario: Backup/restore boundary documented
    Tool: Bash
    Steps: Grep runbook for pg_dump/psql retained operational boundary.
    Expected: Documentation explains why backup/restore remain SQL admin scripts.
    Evidence: .omo/evidence/task-8-operational-boundary.txt
  ```

  **Commit**: NO | Message: `docs(db): document automigrate workflow` | Files: [`scripts/*`, `docs/runbook.md`, `.env.example`]

- [ ] 9. Rewrite and expand Postgres integration tests for GORM parity

  **What to do**: Replace SQL migrator integration tests with GORM/AutoMigrate tests. Add tests for schema creation, CRUD parity, zero-value updates, nullable fields, UUID defaults, JSONB payloads, text arrays, unique constraints, token atomicity, alert rows-affected checks, and outbox concurrent claiming. Ensure tests skip clearly when DSN is absent but are documented as required for acceptance.
  **Must NOT do**: Do not rely on SQLite. Do not keep stale migration version tests.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: comprehensive test rewrite across persistence behavior.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - database tests only.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Task 10 | Blocked By: Tasks 4-7

  **References**:
  - Current integration test: `internal/repository/repository_test.go`.
  - Notification tests: `internal/notifications/worker_test.go`.
  - Token tests: `internal/tokens/service_test.go`.
  - Local Postgres: `docker-compose.yml`, `scripts/local-dev.sh`.

  **Acceptance Criteria**:
  - [ ] No test asserts SQL migration version numbers.
  - [ ] Postgres integration test creates an isolated schema/database, runs AutoMigrate, and tears down safely.
  - [ ] All required parity tests pass against Postgres with the documented DSN.
  - [ ] `go test -count=1 ./...` still passes when DSN is absent via explicit skip messages.

  **QA Scenarios**:
  ```
  Scenario: Required Postgres integration suite
    Tool: Bash
    Steps: Start local deps; run documented `BIMP_TEST_POSTGRES_DSN=... go test -count=1 -v ./internal/repository ./internal/notifications`.
    Expected: AutoMigrate, CRUD, constraints, token, alert, and outbox locking tests pass.
    Evidence: .omo/evidence/task-9-postgres-integration.txt

  Scenario: Fast suite remains dependency-light
    Tool: Bash
    Steps: Run `env -u BIMP_TEST_POSTGRES_DSN -u BIMP_POSTGRES_DSN go test -count=1 ./...`.
    Expected: Fast suite passes with explicit integration-test skip messages, no hidden failures.
    Evidence: .omo/evidence/task-9-fast-suite.txt
  ```

  **Commit**: NO | Message: `test(db): add gorm postgres parity suite` | Files: [`internal/repository/*_test.go`, `internal/notifications/*_test.go`, `internal/tokens/*_test.go`]

- [ ] 10. Remove old SQL migrator ownership and finalize cleanup

  **What to do**: Remove or quarantine old handwritten SQL migration files and the SQL migrator from production code. Search for all `database/sql`, `sql.Open`, raw SQL strings, `.sql` files, `schema_migrations`, and migrator references. Keep only explicitly allowed operational boundaries: backup/restore `pg_dump`/`psql` and any intentionally documented outbox locking SQL fragment if GORM clauses cannot express it safely. Update docs and final checks. Run full verification.
  **Must NOT do**: Do not delete operational backup/restore scripts. Do not leave stale docs claiming SQL migrations are used.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: cross-cutting cleanup and final verification.
  - Skills: [] - no specialized skill required.
  - Omitted: [`git-master`] - no commit unless user asks.

  **Parallelization**: Can Parallel: NO | Wave 2 | Blocks: Final Verification | Blocked By: Tasks 1-9

  **References**:
  - All previous task outputs.
  - Searches: `database/sql`, `sql.Open`, `schema_migrations`, `NewMigrator`, `migrations/`, `SELECT `, `INSERT `, `UPDATE `, `DELETE ` in Go code.

  **Acceptance Criteria**:
  - [ ] `go test -count=1 ./...` exits `0`.
  - [ ] `go install ./...` exits `0`.
  - [ ] `./scripts/final-check.sh` exits `0`.
  - [ ] Search results show no production repository-owned `database/sql` or handwritten migration usage except documented boundaries.
  - [ ] Plan-specific Postgres integration command passes or records an environment blocker if Docker/Postgres is unavailable.

  **QA Scenarios**:
  ```
  Scenario: Final static and build checks
    Tool: Bash
    Steps: Run `go test -count=1 ./...`, `go install ./...`, and `./scripts/final-check.sh`.
    Expected: All commands exit 0.
    Evidence: .omo/evidence/task-10-final-static.txt

  Scenario: SQL ownership inventory
    Tool: Bash
    Steps: Search for `database/sql`, `sql.Open`, `NewMigrator`, `schema_migrations`, and raw SQL strings in Go code/scripts.
    Expected: Only documented backup/restore/admin or intentional locking exceptions remain.
    Evidence: .omo/evidence/task-10-sql-inventory.txt
  ```

  **Commit**: NO | Message: `chore(db): remove legacy sql migration path` | Files: [all changed DB/docs/test files]

## Final Verification Wave (MANDATORY — after ALL implementation tasks)
> 4 review agents run in PARALLEL. ALL must APPROVE. Present consolidated results to user and get explicit "okay" before completing.
> **Do NOT auto-proceed after verification. Wait for user's explicit approval before marking work complete.**
> **Never mark F1-F4 as checked before getting user's okay.** Rejection or user feedback -> fix -> re-run -> present again -> wait for okay.
- [ ] F1. Plan Compliance Audit — oracle
- [ ] F2. Code Quality Review — unspecified-high
- [ ] F3. Real Manual QA — unspecified-high
- [ ] F4. Scope Fidelity Check — deep

## Commit Strategy
- Do not commit unless user explicitly asks.
- If commits are later requested, use atomic commits by wave or task.
- Never commit `.env`, real secrets, raw media, `.omo/evidence/`, or local database artifacts unless explicitly requested.

## Success Criteria
- Application-owned database access is GORM-based.
- AutoMigrate creates a clean local/dev/test schema.
- `cmd/migrate` exposes AutoMigrate/status/reset workflow with destructive reset guard.
- Product behavior remains unchanged for upload/review, processing, feedback, tokens, alerts, and notifications.
- Outbox duplicate-delivery protection remains proven by tests.
- Operational backup/restore remains documented and functional.
- Fast and Postgres-backed verification gates are documented and executable.
