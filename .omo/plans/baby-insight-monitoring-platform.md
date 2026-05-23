# Baby Insight Monitoring Platform — iMessage-Only Mac Mini Vertical Slice

## TL;DR
> **Summary**: Build the first local-first BIMP vertical slice as a greenfield Go backend deployed to OrbStack/k3s on a Mac mini, with Hermes running as a macOS host service for iMessage-only parent interaction. Clips stay local behind Tailscale-protected upload/review links; iMessage carries only commands, summaries, links, and feedback prompts.
> **Deliverables**:
> - Go backend with upload/review APIs, signed tokens, Postgres metadata, MinIO object storage, deterministic alert rules, feedback commands, outbox notifications, and stub inference.
> - OrbStack/k3s deployment for backend, Postgres, MinIO, host-mounted persistence, backup/restore, and retention cleanup.
> - macOS-host Hermes integration using Apple iMessage skill, dedicated iCloud account, Joe/Emily allowlist placeholders, and narrow authenticated backend calls.
> - Tailscale Serve exposure for upload/review links without sending raw clips through iMessage or remote models.
> **Effort**: Large
> **Parallel**: YES - 4 implementation waves + final verification wave
> **Critical Path**: Task 1 → Task 2/3/4 → Task 6/7/8 → Task 10 → Task 12 → Final Verification

## Context

### Original Request
- User provided `docs/PRD.md` for the Baby Insight Monitoring Platform and asked how to bring it to life.
- User later narrowed the first slice to an iMessage-only Mac mini local system with Hermes as the primary interface.

### Interview Summary
- Repository is greenfield: no source code, manifests, tests, CI, or app scaffolding exists.
- First slice is Mac-mini-only: no Raspberry Pi/device nodes yet.
- Parent interface is iMessage only: no Telegram and no Next.js in slice one.
- The system gets a dedicated iCloud account/email; allowed contacts are Joe and Emily via config placeholders only.
- Hermes runs outside k3s as a macOS host service so it can access Messages.app and the Hermes Apple iMessage skill.
- Backend stack runs in OrbStack Linux VM/k3s.
- Go backend owns APIs, storage, deterministic safety, inference boundary, feedback parsing, and notification outbox.
- Clips/audio stay local: iMessage sends Tailscale-protected links and summaries only.
- Inference starts as a deterministic stub. Remote providers may receive text/metadata only; raw media never leaves local storage by default.

### Metis Review (gaps addressed)
- Host-to-k3s networking is fixed as: k3s backend service → macOS `kubectl port-forward` on `127.0.0.1:18080` → Tailscale Serve tailnet HTTPS URL for caregiver upload/review links.
- Contact allowlist is config-driven with placeholders; unknown senders are ignored/logged with no sensitive response.
- Hermes lifecycle is explicit: macOS host service, launchd plist, Messages.app/iCloud prerequisites, permissions checklist, restart/backoff.
- Link auth is explicit: scoped HMAC or random-token records, upload/review scope, 30-minute upload/review TTL, one-time upload token, caregiver binding.
- Data model is explicit: infant, caregiver, clip, upload, analysis, alert, notification, feedback, outbox event, reminder.
- Retention is concrete: raw clips 30 days, failed/partial uploads 24 hours, analysis metadata 365 days, feedback/audit records retained indefinitely unless explicit delete command is implemented later.
- Alert dedupe/suppression is concrete: same infant + same rule + same source suppressed for 30 minutes.
- Time handling is explicit: UTC in storage; `BIMP_TIMEZONE` required for display/reminder copy; `.env.example` uses `America/Los_Angeles` as a placeholder.
- Feedback commands are text-based for iMessage: `DONE`, `NO`, `SNOOZE`, `FEED`, `DIAPER`, `REMIND`, `HELP`.

## Work Objectives

### Core Objective
Create an end-to-end, local-first baby monitoring vertical slice where an allowlisted parent can interact over iMessage, receive a local upload/review link, upload a test clip, get a non-medical analysis/alert summary from stub inference and deterministic rules, respond with structured iMessage feedback, and have all metadata/media/audit trail stored locally.

### Deliverables
- Greenfield Go module and service layout.
- Postgres schema and repository layer.
- MinIO-backed object storage interface.
- Signed upload/review link APIs.
- Stub inference provider with capability-gated schema for future remote/Ollama providers.
- Conservative deterministic alert engine.
- Postgres outbox and in-process worker for Hermes/iMessage notifications.
- Hermes macOS host-service integration contract and launchd setup docs/scripts.
- OrbStack/k3s manifests for backend, Postgres, MinIO, host-mounted persistence.
- Tailscale Serve setup for tailnet-only upload/review URLs.
- Backup, restore, retention cleanup, and agent-executable verification.

### Definition of Done (verifiable conditions with commands)
- `go test ./...` passes.
- `go install ./...` succeeds; do not use `go build` as the primary build verification.
- `kubectl -n baby-agent get pods` shows backend, Postgres, and MinIO pods ready.
- `kubectl -n baby-agent rollout status deploy/bimp-api` succeeds.
- `curl -fsS http://127.0.0.1:18080/healthz` returns HTTP 200 through macOS port-forward.
- Tailscale Serve URL returns HTTP 200 for `/healthz` from a tailnet client.
- Valid upload token accepts a supported fixture clip; expired/invalid/oversized/unsupported uploads are rejected.
- Stub inference creates advisory analysis metadata without remote raw media calls.
- Deterministic alert tests pass for sustained fussiness ≥10 minutes, below-threshold no-alert, failed analysis, upload failure, reminder overdue, and duplicate suppression.
- Outbox worker records notification delivery attempts and supports retry without duplicate alert spam.
- Hermes/iMessage smoke test confirms allowlisted sender can trigger `HELP` and unauthorized sender is ignored/logged with no sensitive response.
- Backup artifacts can restore Postgres metadata and MinIO object availability in a fresh namespace.

### Must Have
- Local-first storage and processing defaults.
- iMessage-only interface through dedicated iCloud identity.
- Joe/Emily allowlist via config placeholders; no real contact values committed.
- Hermes outside k3s on macOS host.
- Go backend inside OrbStack/k3s.
- Tailscale-protected upload/review links.
- Non-medical, assistive copy only.
- TDD for critical paths.

### Must NOT Have (guardrails, AI slop patterns, scope boundaries)
- Do not build Next.js.
- Do not build Telegram support.
- Do not install/use BlueBubbles in slice one.
- Do not build Raspberry Pi/device ingestion.
- Do not add NATS, MQTT, or Kafka.
- Do not run Hermes as a k3s pod in slice one.
- Do not give Hermes direct Postgres, MinIO, filesystem, camera, kubectl, or infra access.
- Do not send raw clips/audio over iMessage.
- Do not send raw clips/audio to remote model providers.
- Do not make medical diagnoses or imply medical certainty.
- Do not allow LLM/provider output to create, suppress, or override deterministic alerts.
- Do not store real Joe/Emily phone/email/iCloud identifiers in the repository.
- Do not add autonomous escalation.

## Verification Strategy
> ZERO HUMAN INTERVENTION - all verification is agent-executed.
- Test decision: TDD critical paths with Go `testing`, repository/integration tests for Postgres/MinIO, and Playwright/curl QA for upload/review link flows.
- QA policy: Every task has agent-executed happy and failure scenarios.
- Evidence: `.omo/evidence/task-{N}-{slug}.{ext}`
- Build command policy: use `go install ./...`, not `go build`, per user instruction.

## Execution Strategy

### Parallel Execution Waves
> Target: 5-8 tasks per wave. <3 per wave (except final) = under-splitting.
> Extract shared dependencies as Wave-1 tasks for max parallelism.

Wave 1: Tasks 1-5 — scaffolding, config/contracts, schema, storage, inference, safety contract.
Wave 2: Tasks 6-10 — upload/review APIs, feedback commands, outbox, reminders/tracking, k3s/Tailscale base.
Wave 3: Tasks 11-13 — Hermes macOS service, backup/retention, end-to-end QA/runbook.
Wave 4: Task 14 — consolidation hardening after all core pieces exist.

### Dependency Matrix (full, all tasks)
- Task 1 blocks Tasks 2-14.
- Task 2 blocks Tasks 6, 7, 8, 9, 12, 14.
- Task 3 blocks Tasks 6, 12, 14.
- Task 4 blocks Tasks 6, 7, 14.
- Task 5 blocks Tasks 7, 8, 14.
- Task 6 blocks Tasks 10, 11, 13, 14.
- Task 7 blocks Tasks 8, 13, 14.
- Task 8 blocks Tasks 11, 13, 14.
- Task 9 blocks Tasks 11, 12, 13, 14.
- Task 10 blocks Tasks 11, 13, 14.
- Task 11 blocks Tasks 13, 14.
- Task 12 blocks Tasks 13, 14.
- Task 13 blocks Task 14.
- Task 14 blocks final verification.

### Agent Dispatch Summary (wave → task count → categories)
- Wave 1 → 5 tasks → `unspecified-high`, `quick`
- Wave 2 → 5 tasks → `unspecified-high`, `visual-engineering` for upload/review link QA only
- Wave 3 → 3 tasks → `unspecified-high`, `deep`
- Wave 4 → 1 task → `unspecified-high`

## TODOs
> Implementation + Test = ONE task. Never separate.
> EVERY task MUST have: Agent Profile + Parallelization + QA Scenarios.

- [x] 1. Create greenfield Go service scaffold and configuration contract

  **What to do**: Create a Go module and repository layout for a single backend service plus scripts/docs needed by later tasks. Include `.env.example` with placeholders only: `BIMP_TIMEZONE`, `BIMP_PUBLIC_BASE_URL`, `BIMP_INTERNAL_BASE_URL`, `BIMP_HERMES_SHARED_SECRET`, `BIMP_ALLOWED_IMESSAGE_HANDLES`, `BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER`, Postgres DSN, MinIO endpoint/credentials, token signing secret, Tailscale hostname. Add config loading that fails fast when required runtime values are missing and never logs secrets. Add initial `/healthz` endpoint.
  **Must NOT do**: Do not add Next.js, Telegram, BlueBubbles, Raspberry Pi code, NATS/MQTT, real contact identifiers, or remote inference clients.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: greenfield structure and config choices affect every later task.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`, `git-master`] - no browser or git operations needed in this task.

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: Tasks 2-14 | Blocked By: none

  **References**:
  - PRD: `docs/PRD.md:8-18` - product overview and local-first purpose.
  - PRD: `docs/PRD.md:105-118` - namespace and sandboxing recommendations.
  - User instruction: use `go install`, not `go build`, for build verification.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes.
  - [ ] `go install ./...` succeeds.
  - [ ] `BIMP_ALLOWED_IMESSAGE_HANDLES` in `.env.example` contains placeholders such as `REPLACE_WITH_JOE_HANDLE,REPLACE_WITH_EMILY_HANDLE`, not real values.
  - [ ] Starting the service with missing required config exits non-zero and prints missing key names without secret values.
  - [ ] `curl -fsS http://127.0.0.1:8080/healthz` returns HTTP 200 in local process mode.

  **QA Scenarios**:
  ```
  Scenario: Local service health starts with placeholder-safe config
    Tool: Bash
    Steps: Copy .env.example to a temp env file, replace only non-secret local dev values, run service on 127.0.0.1:8080, curl /healthz.
    Expected: HTTP 200 with JSON status; logs contain no configured secrets or real contact handles.
    Evidence: .omo/evidence/task-1-scaffold-health.txt

  Scenario: Missing required config fails safely
    Tool: Bash
    Steps: Start service with BIMP_HERMES_SHARED_SECRET omitted.
    Expected: Process exits non-zero; output names missing key and does not print any secret values.
    Evidence: .omo/evidence/task-1-config-failure.txt
  ```

  **Commit**: NO | Message: `chore(scaffold): initialize bimp backend` | Files: [planned source/config files]

- [x] 2. Implement Postgres schema, domain repositories, and migration runner

  **What to do**: Add migrations and repository tests for minimum entities: `infants`, `caregivers`, `clips`, `uploads`, `analyses`, `alerts`, `notifications`, `feedback`, `outbox_events`, `reminders`. Store timestamps in UTC. Require `caregivers.handle_hash` or equivalent non-plain identifier in DB; real iMessage handles stay in runtime config only. Add migration up/down commands. Include seed fixture for one test infant and placeholder caregiver labels only.
  **Must NOT do**: Do not create generic storage abstraction over Postgres; use domain repositories. Do not store real contact identifiers.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: schema is shared foundation for all core flows.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - database task only.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 6,7,8,9,12,14 | Blocked By: Task 1

  **References**:
  - PRD: `docs/PRD.md:21-30` - tracking categories.
  - PRD: `docs/PRD.md:55-62` - parent feedback loop.
  - PostgreSQL RLS/security docs: https://www.postgresql.org/docs/current/ddl-rowsecurity.html

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes repository tests against disposable Postgres.
  - [ ] Migration command applies all migrations to empty DB and reports current version.
  - [ ] Down migration or reset command works in disposable test DB.
  - [ ] Repository tests cover create/read/update for uploads, analyses, alerts, feedback, reminders, and outbox events.
  - [ ] Real iMessage handles are not persisted in plaintext.

  **QA Scenarios**:
  ```
  Scenario: Migrations create required schema
    Tool: Bash
    Steps: Start disposable Postgres, run migration up, query information_schema for required tables.
    Expected: All required tables exist with UTC timestamp fields and foreign keys.
    Evidence: .omo/evidence/task-2-migrations.txt

  Scenario: Plain contact handle is not stored
    Tool: Bash
    Steps: Insert caregiver using test handle test-parent@example.invalid, query caregiver columns.
    Expected: Plain input handle is absent; only hash/label/config reference is stored.
    Evidence: .omo/evidence/task-2-contact-privacy.txt
  ```

  **Commit**: NO | Message: `feat(db): add bimp domain schema` | Files: [planned migration/repository files]

- [x] 3. Implement MinIO blob storage interface with local-only clip handling

  **What to do**: Add a `BlobStore` interface and MinIO implementation for clip objects. Use opaque object keys, content-type validation, max file size default 100 MB, checksum recording, and no public bucket policy. Add tests with a disposable MinIO/S3-compatible endpoint. Store raw clips only in MinIO; metadata belongs in Postgres.
  **Must NOT do**: Do not expose raw MinIO URLs to caregivers. Do not send media to iMessage or remote providers.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: secure media storage is central to privacy.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - storage API only.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 6,12,14 | Blocked By: Task 1

  **References**:
  - PRD: `docs/PRD.md:147-159` - local deployment and local inference MVP.
  - MinIO S3-compatible local object storage concept: https://min.io/docs/minio/kubernetes/upstream/

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes blob-store unit/integration tests.
  - [ ] Supported MIME types are limited to `video/mp4`, `video/quicktime`, `audio/wav`, `audio/mpeg`, and `application/octet-stream` only when filename/extension is also allowed.
  - [ ] Oversized object upload is rejected before object is committed.
  - [ ] Object keys are opaque and contain no infant/caregiver/contact names.
  - [ ] Raw object URLs are never returned by public/review APIs.

  **QA Scenarios**:
  ```
  Scenario: Valid fixture clip stored privately
    Tool: Bash
    Steps: Run storage integration test with MinIO, upload fixtures/sample-crying-10m.mp4 through BlobStore.
    Expected: Object exists under opaque key; metadata checksum matches; bucket policy is private.
    Evidence: .omo/evidence/task-3-minio-valid.txt

  Scenario: Unsupported or oversized media rejected
    Tool: Bash
    Steps: Attempt to store .exe fixture and a generated file over configured max size.
    Expected: Store returns validation error; no object remains in bucket.
    Evidence: .omo/evidence/task-3-minio-reject.txt
  ```

  **Commit**: NO | Message: `feat(storage): add private minio blob store` | Files: [planned storage files]

- [x] 4. Define inference provider contract and deterministic stub provider

  **What to do**: Create capability-gated inference contract for `text`, `vision`, and `audio` providers, but implement only a deterministic stub in slice one. Stub input accepts local clip metadata and optional test override labels; output schema includes `labels`, `observed_duration_seconds`, `confidence`, `summary`, `provider`, `raw_media_remote=false`, and `advisory_only=true`. Add a guard that rejects remote-provider requests containing raw media. Add timeout/malformed-result tests.
  **Must NOT do**: Do not call Ollama, OpenAI, Anthropic, Gemini, or any remote provider with raw clips/audio. Do not use model output as alert authority.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: inference boundary controls future extension and privacy.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - backend contract only.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 6,7,14 | Blocked By: Task 1

  **References**:
  - PRD: `docs/PRD.md:47-54` - multimodal classification intent.
  - PRD: `docs/PRD.md:137-146` - LLMs summarize/contextualize but must not diagnose or override deterministic rules.
  - Ollama vision/capability docs: https://github.com/ollama/ollama/blob/91c8e5e1a8bf5401ab9eb503e93b2adb13c065f6/docs/capabilities/vision.mdx#L5-L15

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes inference contract tests.
  - [ ] Stub provider can emit `fussiness` with `observed_duration_seconds=600` from fixture metadata.
  - [ ] Remote provider path rejects raw media payloads with a typed privacy error.
  - [ ] Malformed inference result is converted to failed analysis without panic.

  **QA Scenarios**:
  ```
  Scenario: Stub emits deterministic advisory result
    Tool: Bash
    Steps: Run inference test fixture with label=fussiness and duration=600.
    Expected: Analysis result includes advisory_only=true, raw_media_remote=false, confidence, and deterministic summary.
    Evidence: .omo/evidence/task-4-stub-inference.txt

  Scenario: Remote raw media attempt blocked
    Tool: Bash
    Steps: Run test that constructs remote provider request with clip bytes/object key marked raw-media.
    Expected: Request is rejected before network call; audit event records privacy block.
    Evidence: .omo/evidence/task-4-remote-media-block.txt
  ```

  **Commit**: NO | Message: `feat(inference): add stub provider contract` | Files: [planned inference files]

- [x] 5. Implement deterministic safety rules, copy templates, and suppression policy

  **What to do**: Implement conservative MVP rules:
  1. Sustained fussiness/crying alert when analysis label is `crying` or `fussiness` and observed/aggregated duration is ≥600 seconds within a 15-minute window.
  2. Failed analysis alert immediately.
  3. Upload processing failure alert immediately.
  4. Reminder overdue alert when pending reminder is ≥15 minutes overdue.
  Suppress duplicate alert for same infant + rule + source for 30 minutes. Store all timestamps UTC; render copy with configured `BIMP_TIMEZONE`. Use non-medical templates only.
  **Must NOT do**: Do not mention diagnoses, gas certainty, disease, emergency escalation, or model certainty. Do not let LLM/provider output create/override alerts.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: safety rules require precision and test coverage.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - pure backend logic.

  **Parallelization**: Can Parallel: YES | Wave 1 | Blocks: Tasks 7,8,14 | Blocked By: Task 1

  **References**:
  - PRD: `docs/PRD.md:119-128` - notification language philosophy.
  - PRD: `docs/PRD.md:129-146` - deterministic safety and LLM limits.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes alert rule table tests.
  - [ ] Below-threshold `fussiness` at 599 seconds produces no alert.
  - [ ] `fussiness` at 600 seconds produces exactly one alert.
  - [ ] Duplicate same rule/source inside 30 minutes is suppressed.
  - [ ] User-facing alert copy contains no diagnosis terms and includes assistive/non-medical framing.

  **QA Scenarios**:
  ```
  Scenario: Sustained fussiness creates non-medical alert
    Tool: Bash
    Steps: Run alert engine fixture with fussiness duration 600 seconds.
    Expected: One alert with severity=check, non-medical copy, and suppression key.
    Evidence: .omo/evidence/task-5-sustained-fussiness.txt

  Scenario: Duplicate and below-threshold alerts suppressed
    Tool: Bash
    Steps: Run fixtures for 599 seconds and repeated 600-second event within 30 minutes.
    Expected: 599-second case creates no alert; duplicate case records suppression and no new notification.
    Evidence: .omo/evidence/task-5-suppression.txt
  ```

  **Commit**: NO | Message: `feat(alerts): add deterministic safety rules` | Files: [planned alert files]

- [x] 6. Build signed upload and review link APIs

  **What to do**: Implement Go HTTP endpoints for creating upload/review tokens, uploading clips, reviewing analysis summaries, and submitting link-based feedback. Token records must be scoped (`upload`, `review`, `feedback`), caregiver-bound, single-use for upload, 30-minute TTL for upload/review, 24-hour TTL for feedback, and stored hashed. Upload endpoint validates token, MIME, size, checksum, and writes metadata/object atomically enough to recover partial failures. Review endpoint never exposes raw MinIO URLs.
  **Must NOT do**: Do not require a browser app framework. Do not return raw object URLs. Do not accept unauthenticated uploads.

  **Recommended Agent Profile**:
  - Category: `visual-engineering` - Reason: includes simple upload/review web forms requiring Playwright verification, but no full frontend app.
  - Skills: [`playwright`] - required for browser QA of upload/review forms.
  - Omitted: [`frontend-ui-ux`] - minimal functional forms only; no design system.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 10,11,13,14 | Blocked By: Tasks 2,3,4

  **References**:
  - PRD: `docs/PRD.md:39-46` - event capture/upload intent.
  - PRD: `docs/PRD.md:55-62` - feedback loop.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes upload/review token tests.
  - [ ] `curl` valid upload flow returns 201 and creates upload, clip, and analysis records.
  - [ ] Expired, invalid, wrong-scope, reused upload token requests return 401 or 403.
  - [ ] Oversized/unsupported uploads return 415 or 413 and leave no committed clip object.
  - [ ] Playwright uploads a fixture through Tailscale/local review page and sees non-medical status text.

  **QA Scenarios**:
  ```
  Scenario: Valid upload and review link flow
    Tool: Playwright
    Steps: Open generated upload URL, select fixtures/sample-fussiness-10m.mp4, submit, then open returned review URL.
    Expected: Upload succeeds; review page shows analysis summary, no raw object URL, and feedback options/command code.
    Evidence: .omo/evidence/task-6-upload-review.png

  Scenario: Expired token rejects upload
    Tool: Bash
    Steps: Generate token with expired timestamp or force expiry in test DB; POST fixture to upload endpoint.
    Expected: HTTP 401/403; no object exists in MinIO; audit event records rejected token.
    Evidence: .omo/evidence/task-6-expired-token.txt
  ```

  **Commit**: NO | Message: `feat(api): add signed upload review links` | Files: [planned API/template files]

- [x] 7. Connect upload processing to stub inference and alert creation

  **What to do**: Implement processing flow: uploaded clip → persisted metadata/object → stub inference analysis → deterministic alert evaluation → outbox event if notification needed. Use synchronous service calls in process. Failed inference or storage states must create failed-analysis/upload-failure alerts as applicable. Include idempotency so reprocessing the same upload does not duplicate alerts.
  **Must NOT do**: Do not introduce NATS/MQTT. Do not make network calls to model providers for raw media.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: core vertical flow and idempotency.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - API/service tests only; browser path covered in Task 6.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 8,13,14 | Blocked By: Tasks 2,4,5

  **References**:
  - PRD: `docs/PRD.md:47-54` - classification inputs.
  - PRD: `docs/PRD.md:129-146` - deterministic safety vs LLM role.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes upload processing integration tests.
  - [ ] Valid uploaded fixture with stub label `fussiness` and duration 600 creates analysis + alert + outbox event.
  - [ ] Reprocessing same upload does not create duplicate alert/outbox records.
  - [ ] Stub provider failure creates failed-analysis alert and outbox event.

  **QA Scenarios**:
  ```
  Scenario: Upload processing creates alert outbox
    Tool: Bash
    Steps: POST fixture with stub metadata label=fussiness duration=600; query API/admin test endpoint or DB through test harness.
    Expected: One analysis, one alert, one pending outbox event.
    Evidence: .omo/evidence/task-7-processing-alert.txt

  Scenario: Reprocessing is idempotent
    Tool: Bash
    Steps: Invoke processing twice for same upload ID.
    Expected: Second run returns already-processed result; alert/outbox counts remain unchanged.
    Evidence: .omo/evidence/task-7-idempotency.txt
  ```

  **Commit**: NO | Message: `feat(processing): wire upload inference alerts` | Files: [planned processing files]

- [x] 8. Implement iMessage feedback command parsing and caregiver tracking flows

  **What to do**: Implement backend endpoints/tools Hermes can call after parsing or forwarding iMessage text. Supported commands:
  - `HELP` returns safe command list.
  - `FEED <infant> <breast|bottle|solid> [amount] [note]` logs feed.
  - `DIAPER <infant> <wet|dirty|both> [note]` logs diaper.
  - `REMIND <infant> <feed|diaper|intervention> in <duration>` creates reminder.
  - `DONE <code> [note]` confirms alert/reminder/intervention.
  - `NO <code> [correction]` marks alert as incorrect/corrected.
  - `SNOOZE <code> <minutes>` snoozes pending reminder/alert; max 120 minutes.
  Unknown/ambiguous commands return safe help text only for allowlisted senders.
  **Must NOT do**: Do not implement free-form medical advice. Do not accept commands from non-allowlisted senders.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: command grammar, audit trail, and safety UX.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - command parser tested via API/curl.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 11,13,14 | Blocked By: Tasks 2,5,7

  **References**:
  - PRD: `docs/PRD.md:21-38` - tracking and reminder features.
  - PRD: `docs/PRD.md:55-62` - confirmation/correction/intervention/outcome feedback.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes command parser table tests.
  - [ ] Allowlisted `HELP` returns supported command list.
  - [ ] Unknown sender commands are ignored/logged with no sensitive response.
  - [ ] `DONE`, `NO`, and `SNOOZE` update feedback/audit state for valid codes.
  - [ ] Invalid/expired code returns non-sensitive correction prompt.

  **QA Scenarios**:
  ```
  Scenario: Allowlisted parent logs feedback
    Tool: Bash
    Steps: POST simulated Hermes command from allowed placeholder handle: DONE ABC123 burped and settled.
    Expected: Feedback row created, alert/reminder marked confirmed, safe response text returned.
    Evidence: .omo/evidence/task-8-feedback-done.txt

  Scenario: Non-allowlisted sender ignored
    Tool: Bash
    Steps: POST same command from unknown handle.
    Expected: HTTP 204 or safe ignored status; no feedback mutation; audit log records denied sender without leaking data.
    Evidence: .omo/evidence/task-8-unauthorized-sender.txt
  ```

  **Commit**: NO | Message: `feat(feedback): add imessage command flows` | Files: [planned command/feedback files]

- [x] 9. Implement Postgres outbox and in-process notification worker

  **What to do**: Add outbox worker that polls pending notification events, renders non-medical message templates, calls the narrow Hermes delivery endpoint/tool, retries transient failures with exponential backoff, and marks delivered/failed. Include dedupe by alert/reminder/feedback code. Worker must start/stop gracefully and recover after restart.
  **Must NOT do**: Do not introduce NATS/MQTT or a separate queue. Do not let Hermes generate safety copy freely.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: reliability and duplicate prevention.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - worker tests via Go/curl.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 11,12,13,14 | Blocked By: Tasks 2,5

  **References**:
  - PRD: `docs/PRD.md:80-93` - Hermes responsibilities and restrictions.
  - PRD: `docs/PRD.md:119-128` - notification philosophy.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes outbox retry/dedupe tests.
  - [ ] Pending event is delivered to fake Hermes client and marked delivered.
  - [ ] Transient Hermes failure retries without duplicate user-visible delivery.
  - [ ] Permanent failure is recorded with redacted error details.
  - [ ] Rendered messages include no raw media URLs and no diagnosis language.

  **QA Scenarios**:
  ```
  Scenario: Outbox delivers one notification
    Tool: Bash
    Steps: Insert pending outbox alert event, run worker with fake Hermes endpoint, inspect delivered state.
    Expected: One POST to fake Hermes endpoint; event marked delivered; message has safe template and review link.
    Evidence: .omo/evidence/task-9-outbox-delivery.txt

  Scenario: Hermes endpoint failure retries safely
    Tool: Bash
    Steps: Fake Hermes endpoint returns 500 twice then 200; run worker.
    Expected: Backoff attempts recorded; exactly one final delivered notification; no duplicate event rows.
    Evidence: .omo/evidence/task-9-outbox-retry.txt
  ```

  **Commit**: NO | Message: `feat(notifications): add postgres outbox worker` | Files: [planned outbox files]

- [x] 10. Add OrbStack/k3s manifests, host port-forward, and Tailscale Serve access

  **What to do**: Create Kubernetes manifests under an infra path for namespace `baby-agent`, backend deployment/service, Postgres, MinIO, secrets/configmap templates, host-mounted PV/PVC definitions, resource limits, non-root containers where applicable, readiness/liveness probes. Use macOS host `kubectl port-forward svc/bimp-api 18080:8080` managed by launchd for MVP host-to-k3s access. Use Tailscale Serve on macOS host to expose tailnet HTTPS URL to `http://127.0.0.1:18080`. Document OrbStack prerequisites and verification commands.
  **Must NOT do**: Do not install Tailscale Kubernetes operator in slice one unless required by verification failure. Do not expose service publicly outside tailnet. Do not commit secrets.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: local deployment, persistence, networking.
  - Skills: [] - no specialized skill required.
  - Omitted: [`git-master`] - no git operations needed.

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: Tasks 11,13,14 | Blocked By: Task 6

  **References**:
  - PRD: `docs/PRD.md:63-78` - target architecture.
  - PRD: `docs/PRD.md:105-118` - namespace and sandboxing recommendations.
  - k3s requirements: https://github.com/k3s-io/docs/blob/a824d1519edf47971246718ad811da73377c0b4f/docs/installation/requirements.md#L7-L24
  - Tailscale Serve docs: https://tailscale.com/kb/1242/tailscale-serve

  **Acceptance Criteria**:
  - [ ] `kubectl apply --dry-run=server -f infra/k8s/` succeeds against local k3s.
  - [ ] `kubectl -n baby-agent rollout status deploy/bimp-api` succeeds.
  - [ ] Postgres and MinIO use host-mounted persistent paths documented as placeholders.
  - [ ] `curl -fsS http://127.0.0.1:18080/healthz` succeeds through port-forward.
  - [ ] Tailscale Serve URL returns `/healthz` to a tailnet client, and `tailscale serve status` shows no Funnel/public exposure enabled.

  **QA Scenarios**:
  ```
  Scenario: k3s deployment healthy through host port-forward
    Tool: Bash
    Steps: Apply manifests, wait for rollout, start/verify port-forward on 127.0.0.1:18080, curl /healthz.
    Expected: Pods ready; /healthz returns 200 through macOS host loopback.
    Evidence: .omo/evidence/task-10-k3s-portforward.txt

  Scenario: Tailscale Serve exposes tailnet-only review endpoint
    Tool: Bash
    Steps: Configure tailscale serve for localhost:18080, request /healthz from tailnet context, run tailscale serve status.
    Expected: Tailnet request succeeds; serve status shows tailnet-only Serve configuration and no Funnel/public exposure.
    Evidence: .omo/evidence/task-10-tailscale-serve.txt
  ```

  **Commit**: NO | Message: `feat(infra): add local k3s deployment` | Files: [planned infra files]

- [x] 11. Configure Hermes macOS host service and narrow backend tool surface

  **What to do**: Add setup docs/scripts for Hermes on macOS host using the Apple iMessage skill. Include prerequisites: dedicated iCloud account/email signed into Messages.app, `imsg` installed, Full Disk Access, Automation permission, launchd service, restart/backoff, log path, and allowlist config placeholders. Define narrow backend tool/API calls Hermes may use: `create_upload_link`, `submit_command`, `get_help`, `send_notification_status` if needed. Authenticate Hermes-to-Go calls with shared secret or signed requests. Include tests using fake Hermes/iMessage client plus manual-free smoke commands where possible.
  **Must NOT do**: Do not run Hermes inside k3s. Do not grant Hermes terminal, filesystem, DB, MinIO, camera, kubectl, or arbitrary network access. Do not include real iCloud/contact values.

  **Recommended Agent Profile**:
  - Category: `deep` - Reason: host/cluster boundary and Hermes tool constraints are critical safety architecture.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - iMessage tool path is not browser-based.

  **Parallelization**: Can Parallel: YES | Wave 3 | Blocks: Tasks 13,14 | Blocked By: Tasks 6,8,9,10

  **References**:
  - PRD: `docs/PRD.md:80-93` - Hermes responsibilities and restrictions.
  - Hermes iMessage skill: https://hermes-agent.nousresearch.com/docs/user-guide/skills/bundled/apple/apple-imessage
  - Hermes tools model: https://hermes-agent.nousresearch.com/docs/user-guide/features/tools

  **Acceptance Criteria**:
  - [ ] Setup docs list exact macOS permissions and launchd commands.
  - [ ] Hermes service config uses placeholders for iCloud identity and allowed handles only.
  - [ ] Backend rejects Hermes calls missing/invalid shared authentication.
  - [ ] Backend allowlist rejects unknown sender before any sensitive operation.
  - [ ] Fake Hermes client can call `create_upload_link` and receive a Tailscale URL.

  **QA Scenarios**:
  ```
  Scenario: Hermes tool call creates upload link for allowlisted sender
    Tool: Bash
    Steps: POST fake Hermes signed request with allowed placeholder handle to create_upload_link.
    Expected: HTTP 200 with Tailscale upload URL and short code; audit event records allowed sender label only.
    Evidence: .omo/evidence/task-11-hermes-allowed.txt

  Scenario: Unauthorized Hermes or sender rejected
    Tool: Bash
    Steps: POST request with invalid shared secret and then valid secret but unknown sender.
    Expected: Invalid secret returns 401; unknown sender returns ignored/403 with no sensitive payload and no upload token.
    Evidence: .omo/evidence/task-11-hermes-reject.txt
  ```

  **Commit**: NO | Message: `feat(hermes): add macos imessage bridge contract` | Files: [planned Hermes docs/scripts/API files]

- [x] 12. Add backup, restore, retention, and deletion workflows

  **What to do**: Add executable scripts/jobs for Postgres dump, MinIO object backup, restore into disposable namespace, retention cleanup, and deletion audit. Retention defaults: raw clips 30 days; failed/partial upload objects 24 hours; analysis metadata 365 days; feedback/audit records retained indefinitely. Backups write to host-mounted backup path placeholder outside repo. Retention cleanup must delete MinIO objects and mark metadata deleted without orphaning references.
  **Must NOT do**: Do not write backups into the repository. Do not delete audit records during retention cleanup.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: data durability and privacy deletion require careful verification.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - storage/DB workflows only.

  **Parallelization**: Can Parallel: YES | Wave 3 | Blocks: Tasks 13,14 | Blocked By: Tasks 2,3,9

  **References**:
  - PRD: `docs/PRD.md:166-174` - privacy-first, local-first, human-in-loop principles.
  - PostgreSQL backup docs: https://www.postgresql.org/docs/current/backup.html
  - MinIO backup/admin docs: https://min.io/docs/minio/linux/operations/install-deploy-manage/migrate-fs-gateway.html

  **Acceptance Criteria**:
  - [ ] Backup script creates Postgres dump and MinIO object backup artifacts in configured host backup path.
  - [ ] Restore script recreates metadata and object availability in disposable namespace.
  - [ ] Retention cleanup deletes raw clip object older than 30 days and marks clip deleted.
  - [ ] Failed/partial upload older than 24 hours is cleaned.
  - [ ] Audit/feedback records remain after retention cleanup.

  **QA Scenarios**:
  ```
  Scenario: Backup and restore prove object availability
    Tool: Bash
    Steps: Seed one uploaded clip, run backup, restore into disposable namespace, request review metadata and object checksum through internal test command.
    Expected: Restored metadata exists; object checksum matches original; evidence includes artifact paths outside repo.
    Evidence: .omo/evidence/task-12-backup-restore.txt

  Scenario: Retention removes old raw clip but keeps audit
    Tool: Bash
    Steps: Seed clip older than 31 days with feedback/audit, run retention cleanup.
    Expected: Object removed; clip marked deleted; feedback/audit rows remain queryable.
    Evidence: .omo/evidence/task-12-retention.txt
  ```

  **Commit**: NO | Message: `feat(data): add backup restore retention workflows` | Files: [planned scripts/jobs]

- [x] 13. Create end-to-end local QA fixtures, runbook, and evidence workflow

  **What to do**: Add deterministic fixture files/metadata generation, local runbook, QA script, and evidence collection. The end-to-end path must simulate an allowlisted iMessage command, generate upload link, upload test clip through Tailscale/local URL, process stub inference, create alert/outbox, fake-deliver iMessage summary, submit `DONE` or `NO` feedback, and verify audit trail. Include failure path script for invalid sender, expired token, MinIO unavailable, Postgres unavailable, provider failure, and backend down while Hermes receives command.
  **Must NOT do**: Do not require a human to manually send iMessages for automated QA. Real iMessage smoke can be documented separately but not required for acceptance.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: cross-system verification and runbook quality.
  - Skills: [`playwright`] - needed for upload/review link browser QA.
  - Omitted: [`git-master`] - no git operation needed.

  **Parallelization**: Can Parallel: YES | Wave 3 | Blocks: Task 14 | Blocked By: Tasks 6,7,8,9,10,11,12

  **References**:
  - PRD: `docs/PRD.md:147-159` - MVP scope.
  - Metis directive: all QA must be agent-executable and include concrete commands/evidence.

  **Acceptance Criteria**:
  - [ ] `scripts/qa/e2e-local.sh` or equivalent runs without human input against local stack.
  - [ ] Playwright evidence shows upload/review page happy path.
  - [ ] Failure QA covers invalid sender, expired token, unsupported file, duplicate alert suppression, and provider failure.
  - [ ] Runbook includes startup, shutdown, health checks, logs, backup, restore, retention, and Hermes permission checklist.
  - [ ] Evidence files are written under `.omo/evidence/` and not committed unless user requests.

  **QA Scenarios**:
  ```
  Scenario: Full simulated iMessage-to-feedback loop
    Tool: Bash + Playwright
    Steps: Run local stack, fake Hermes allowlisted command, open generated upload link, upload fixture, wait for processing, inspect fake notification, submit DONE feedback.
    Expected: End-to-end script exits 0; records upload, analysis, alert, notification, feedback, and audit trail.
    Evidence: .omo/evidence/task-13-e2e-loop.txt

  Scenario: Multi-failure QA suite
    Tool: Bash
    Steps: Run failure suite for invalid sender, expired token, unsupported file, provider failure, backend unavailable during fake Hermes call.
    Expected: Each failure returns expected status, no sensitive leakage, and recoverable audit/outbox state.
    Evidence: .omo/evidence/task-13-failure-suite.txt
  ```

  **Commit**: NO | Message: `test(e2e): add local vertical slice qa` | Files: [planned fixture/runbook files]

- [x] 14. Harden security, observability, and scope compliance before final review

  **What to do**: Perform implementation hardening after all core flows exist. Add structured redacted logs, health/readiness checks, metrics counters where simple, secret redaction tests, dependency/env validation, container security contexts, request size limits, rate limits for token and command endpoints, and scope compliance checks confirming no forbidden systems were added. Add final checklist to run `go test ./...`, `go install ./...`, k3s rollout, QA script, backup/restore, retention, and Hermes fake-client tests.
  **Must NOT do**: Do not add new product scope. Do not replace stub inference with real model calls.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: cross-cutting hardening and final implementation readiness.
  - Skills: [] - no specialized skill required.
  - Omitted: [`playwright`] - use existing Playwright checks from Task 13 only.

  **Parallelization**: Can Parallel: NO | Wave 4 | Blocks: Final Verification | Blocked By: Tasks 1-13

  **References**:
  - PRD: `docs/PRD.md:113-118` - sandboxing recommendations.
  - PRD: `docs/PRD.md:160-165` - excluded scope.
  - Oracle guardrails from planning: Hermes must remain narrow and outside k3s.

  **Acceptance Criteria**:
  - [ ] `go test ./...` passes including redaction/security/scope tests.
  - [ ] `go install ./...` succeeds.
  - [ ] Scope check confirms no `package.json`, Next.js app, Telegram code, BlueBubbles config, NATS/MQTT manifests, Raspberry Pi agent, or remote raw-media provider is present.
  - [ ] Container manifests include non-root user, read-only root filesystem where compatible, resource requests/limits, and probes.
  - [ ] Logs redact tokens, secrets, iMessage handles, object keys, and raw message content by default.

  **QA Scenarios**:
  ```
  Scenario: Final command checklist passes
    Tool: Bash
    Steps: Run go test ./..., go install ./..., kubectl rollout checks, QA script, backup/restore script, retention script.
    Expected: All commands exit 0; summary written to evidence file.
    Evidence: .omo/evidence/task-14-final-checklist.txt

  Scenario: Forbidden scope absent
    Tool: Bash
    Steps: Run scope-compliance script scanning for forbidden systems and remote raw-media calls.
    Expected: Script exits 0 and lists all forbidden systems as absent.
    Evidence: .omo/evidence/task-14-scope-compliance.txt
  ```

  **Commit**: NO | Message: `chore(hardening): finalize local vertical slice` | Files: [planned hardening files]

## Final Verification Wave (MANDATORY — after ALL implementation tasks)
> 4 review agents run in PARALLEL. ALL must APPROVE. Present consolidated results to user and get explicit "okay" before completing.
> **Do NOT auto-proceed after verification. Wait for user's explicit approval before marking work complete.**
> **Never mark F1-F4 as checked before getting user's okay.** Rejection or user feedback -> fix -> re-run -> present again -> wait for okay.
- [x] F1. Plan Compliance Audit — oracle
- [x] F2. Code Quality Review — unspecified-high
- [x] F3. Real Manual QA — unspecified-high (+ playwright for upload/review link flow)
- [x] F4. Scope Fidelity Check — deep

## Commit Strategy
- Do not commit unless user explicitly asks.
- If commits are later requested, use atomic commits by wave or task with concise messages listed in each task.
- Before any commit, inspect status/diff/log and stage only intended files.
- Never commit `.env`, real iCloud/contact identifiers, secrets, backup artifacts, raw clips, or `.omo/evidence/` unless explicitly requested.

## Success Criteria
- iMessage-only interaction path is implemented through Hermes macOS host service and allowlisted contacts.
- Backend services run in OrbStack/k3s under namespace `baby-agent` with local Postgres/MinIO persistence.
- Tailscale Serve exposes upload/review links to tailnet users without sending clips through iMessage.
- Raw media remains local and is never sent to remote providers by default.
- Deterministic safety rules, feedback commands, and reminder flows are covered by TDD and E2E QA.
- Backup/restore and retention are executable and verified.
- Forbidden systems remain absent from slice one.
