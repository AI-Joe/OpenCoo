# Baby Insight Monitoring Platform Learnings

## Task 1 — Go service scaffold and configuration contract

- Initialized module as `github.com/AI-Joe/coo` with standard-library-only packages for config and HTTP serving.
- Config is environment-driven and treats all Task 1 variables as required. Missing config errors list only environment variable names.
- Secret values for `BIMP_HERMES_SHARED_SECRET`, `BIMP_MINIO_SECRET_KEY`, and `BIMP_TOKEN_SECRET` are redacted in safe summaries; allowed iMessage handles are summarized by count rather than printed.
- The initial API surface is limited to `GET /healthz`, returning `{"status":"ok"}` with HTTP 200.
- `.env.example` contains placeholders only and no real contact identifiers or secrets.

## Task 3 — MinIO blob storage interface

- Added `internal/storage` with a `BlobStore` interface for put/get/delete/exists operations and no raw MinIO URL exposure.
- MinIO storage creates the bucket on startup and clears bucket policy so clip objects remain private by default.
- Clip object keys are UUID-based and generated through `NewObjectKey`, preserving only safe media extensions needed for octet-stream validation.
- `Put` enforces media content-type allowlisting, configurable max object size with a 100MB default, and SHA-256 checksum metadata.
- Integration tests use disposable Docker MinIO containers when Docker is available and skip cleanly when Docker cannot be started.
- Implementation stores only the object body plus `x-amz-meta-checksum`; no presigned URLs or raw MinIO URLs are exposed through the storage interface.
- Review hardening replaced any non-matching existing bucket policy with the private deny policy and restricts object keys to UUID-shaped media keys ending in `.mp4`, `.mov`, `.wav`, or `.mp3`.

## Task 5 — Deterministic alert rules, copy templates, and suppression

- Added `internal/alerts` as a standard-library-only alert package with deterministic MVP rules for sustained fussiness, failed analysis, upload failure, and overdue reminders.
- Alert timestamps are stored in UTC; reminder copy renders due times through the engine timezone supplied from `BIMP_TIMEZONE`.
- Duplicate suppression uses `{infant_id}:{rule_type}:{source_id}` keys with a 30-minute in-memory window and refreshes the in-memory suppression entry for suppressed attempts.
- Copy templates are intentionally assistive and non-medical; tests enforce a banned diagnosis-term list.
- Implemented with `text/template` copy rendering only; invalid engine timezones fall back to UTC for reminder display.

## Task 4 — Inference provider contract and deterministic stub

- Added `internal/inference` as a standard-library-only package with a `Provider` interface, capability enum, and serializable input/result structs.
- Remote inference is explicitly guarded by `ValidateRemoteInput`; `Provider: "remote"` with any `MediaURL` returns `ErrRawMediaRemote` so raw media is not sent to remote providers.
- `StubProvider` is deterministic and advisory-only: sustained fussiness at 600+ seconds yields 0.85 confidence, sustained crying at 600+ seconds yields 0.90 confidence, and all other valid metadata produces a low-confidence observation.
- Malformed stub metadata returns an error-valued `AnalysisResult` instead of panicking or treating model output as alert authority.

## Task 6 — Signed upload and review links

- Added `internal/tokens` with manual HMAC-SHA256 tokens using base64url payload/signature encoding; no JWT dependency is used.
- Token scopes are explicit (`upload`, `review`, `feedback`) with default TTLs of 30 minutes for upload/review and 24 hours for feedback.
- Upload tokens are single-use in memory via a mutex-protected used-token map and are marked used during successful token validation.
- Server upload handlers validate scoped tokens, media type through `internal/storage.ValidateMediaType`, 100MB max size, SHA-256 checksum, private BlobStore writes, and clip repository creation.
- Review HTML renders only analysis summary plus feedback actions; it does not expose MinIO object keys, presigned URLs, or raw storage URLs.

## Task 2 — Postgres schema, migrations, and repositories

- Added `internal/domain` structs for infants, caregivers, clips, uploads, analyses, alerts, notifications, feedback, outbox events, and reminders.
- Added `internal/repository` with thin `database/sql` repositories backed by pgx; repositories only perform CRUD mapping and do not store plaintext caregiver handles.
- Initial migration creates all required entity tables plus `schema_migrations`; timestamps use `TIMESTAMPTZ` defaults and repository scans normalize returned times to UTC.
- Integration tests use `BIMP_TEST_POSTGRES_DSN` or `BIMP_POSTGRES_DSN`, isolate work in a temporary schema, and skip cleanly when Postgres is unavailable.
- Task 4 verification passed with `go test ./internal/inference/...`; full `go install ./...` is currently blocked by existing external imports in repository/storage packages, not by `internal/inference`.

## Task 8 — iMessage feedback command parsing and caregiver tracking

- Added `internal/feedback` with standard-library command parsing for HELP, FEED, DIAPER, REMIND, DONE, NO, and SNOOZE; invalid commands return the safe help text.
- Allowlist middleware uses `X-IMessage-Sender`, normalizes configured handles case-insensitively, logs allowed and denied attempts, and rejects unknown senders with HTTP 403.
- Handler flows hash normalized caregiver handles with SHA-256 before repository lookup/creation, preserving the existing no-plaintext-handle repository pattern.
- DONE/NO create feedback audit records and update the referenced alert through the existing alert repository; the current schema has no alert status column, so no schema change was introduced.
- SNOOZE treats the command code as a reminder ID, enforces the parser's 1-120 minute limit, sets status to `snoozed`, and updates `snoozed_until` in UTC.

## Task 9 — Postgres outbox and in-process notification worker

- Added `internal/notifications` with a Postgres-backed outbox repository for pending event polling, delivered marking, retry scheduling, and terminal failure marking.
- Notification payloads render locally with standard-library templates for alert and reminder messages; Hermes only receives final non-medical copy and does not generate safety copy.
- Worker polls in-process, processes batches of 10, sends through a `HermesClient`, schedules exponential retry delays from 1 minute up to a 15 minute cap, and marks events failed after 5 attempts.
- Unit tests use in-memory fake outbox/Hermes implementations to verify delivery, retry, delivered-event dedupe, max retries, and graceful stop without requiring Postgres or external services.

## Task 7 — Upload processing orchestration

- Added `internal/processing.Service` to orchestrate pending uploads through clip lookup, private blob existence checks, stub inference from metadata only, analysis persistence, alert evaluation, alert persistence, outbox creation, and upload completion.
- Processing is idempotent by returning nil for any upload whose status is not `pending`, preventing duplicate analyses, alerts, or outbox events on repeat calls.
- Storage lookup errors or missing objects create `upload_failure` alerts and outbox events, then mark uploads `failed` with the error message.
- Inference errors or error-valued stub results create `failed_analysis` alerts and outbox events, then mark uploads `failed` with the error message.
- The processing tests use in-memory fakes for repository/storage/inference contracts and pass with `go test ./internal/processing/...`.
