# BIMP runbook

This runbook covers local and k3s operations for the Baby Insight Monitoring Platform (BIMP), including the E2E QA evidence workflow and the Hermes macOS bridge checklist.

## Required environment

Start from `.env.example` and keep secrets on the host or cluster secret store only:

- `BIMP_TIMEZONE`
- `BIMP_PUBLIC_BASE_URL`
- `BIMP_INTERNAL_BASE_URL`
- `BIMP_HERMES_SHARED_SECRET`
- `BIMP_ALLOWED_IMESSAGE_HANDLES`
- `BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER`
- `BIMP_POSTGRES_DSN`
- `BIMP_MINIO_ENDPOINT`
- `BIMP_MINIO_ACCESS_KEY`
- `BIMP_MINIO_SECRET_KEY`
- `BIMP_MINIO_BUCKET`
- `BIMP_TOKEN_SECRET`
- `BIMP_TAILSCALE_HOSTNAME`

Never paste raw secret values into evidence, tickets, or chat. Use the safe config summary in logs when available.

## Startup

### Local API

Use the local Docker stack when running QA from a workstation. It starts Postgres on `localhost:5432` and MinIO on `localhost:9000` with placeholder-only local credentials.

1. Start the local backing services and wait for health checks:

   ```sh
   scripts/local-dev.sh start
   ```

2. Export the required local development environment variables:

   ```sh
   export BIMP_TIMEZONE="America/Los_Angeles"
   export BIMP_PUBLIC_BASE_URL="http://127.0.0.1:8080"
   export BIMP_INTERNAL_BASE_URL="http://127.0.0.1:8080"
   export BIMP_POSTGRES_DSN="postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable"
   export BIMP_MINIO_ENDPOINT="localhost:9000"
   export BIMP_MINIO_ACCESS_KEY="bimp_local_access_key"
   export BIMP_MINIO_SECRET_KEY="bimp_local_secret_key"
   export BIMP_MINIO_BUCKET="bimp-clips"
   export BIMP_TOKEN_SECRET="REPLACE_WITH_LOCAL_TOKEN_SECRET"
   export BIMP_HERMES_SHARED_SECRET="REPLACE_WITH_LOCAL_HERMES_SECRET"
   export BIMP_ALLOWED_IMESSAGE_HANDLES="REPLACE_WITH_JOE_HANDLE,REPLACE_WITH_EMILY_HANDLE"
   export BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER="REPLACE_WITH_SYSTEM_ICLOUD_EMAIL"
   ```

3. Apply database migrations with the migration CLI before starting the API:

   ```sh
   go run ./cmd/migrate up
   ```

   The CLI reads `BIMP_POSTGRES_DSN` and supports `up` and `down` commands for the migrations in `internal/repository/migrations`.

4. Install the current command binaries:

   ```sh
   go install ./...
   ```

5. Start the API:

   ```sh
   go run ./cmd/api
   ```

6. Confirm the API is listening on `127.0.0.1:8080`.

7. Run the local QA scripts against the local stack:

   ```sh
   export BIMP_BASE_URL="${BIMP_INTERNAL_BASE_URL:-http://127.0.0.1:8080}"
   scripts/qa/e2e-local.sh
   scripts/qa/failure-suite.sh
   ```

### k3s deployment

1. Apply namespace, config map, secrets, and backing services first:

   ```sh
   kubectl apply -f infra/k8s/namespace.yaml
   kubectl apply -f infra/k8s/configmap.yaml
   kubectl apply -f infra/k8s/secrets-template.yaml
   kubectl apply -f infra/k8s/postgres-deployment.yaml
   kubectl apply -f infra/k8s/minio-deployment.yaml
   ```

2. Replace template secret values before production use.
3. Deploy the backend:

   ```sh
   kubectl apply -f infra/k8s/backend-deployment.yaml
   ```

4. Wait for rollout:

   ```sh
kubectl -n baby-agent rollout status deployment/bimp-api
   ```

## Shutdown

### Local API

1. Stop the foreground `go run ./cmd/api` process with `Ctrl-C`.
2. Stop local backing services when they are no longer needed:

   ```sh
   scripts/local-dev.sh stop
   ```

3. Confirm the health endpoint no longer responds:

   ```sh
   curl --max-time 5 http://127.0.0.1:8080/healthz
   ```

### k3s deployment

Scale down the backend before backing services:

```sh
kubectl -n baby-agent scale deployment/bimp-api --replicas=0
kubectl -n baby-agent rollout status deployment/bimp-api
```

For maintenance windows, stop Hermes on the macOS host after the backend is drained so Messages.app does not continue forwarding requests to an unavailable API.

## Health checks

Use `/healthz` for API liveness:

```sh
curl -fsS "${BIMP_INTERNAL_BASE_URL%/}/healthz"
```

Expected response:

```json
{"status":"ok"}
```

Operational checks before QA:

- API `/healthz` returns `200`.
- Postgres is reachable through `BIMP_POSTGRES_DSN`.
- MinIO endpoint and bucket are reachable with `BIMP_MINIO_*` credentials.
- Hermes host can reach `BIMP_INTERNAL_BASE_URL` over the private network.
- Messages.app can manually send and receive from the dedicated system iCloud account.

## Logs

### Local

Capture API logs with the shell session that starts `go run ./cmd/api`. For reproducible QA, tee logs into evidence:

```sh
mkdir -p .omo/evidence/manual-$(date -u +%Y%m%dT%H%M%SZ)
go run ./cmd/api 2>&1 | tee .omo/evidence/manual-$(date -u +%Y%m%dT%H%M%SZ)/api.log
```

### k3s

```sh
kubectl -n baby-agent logs deployment/bimp-api --since=30m
kubectl -n baby-agent describe deployment/bimp-api
kubectl -n baby-agent get pods -o wide
```

### Hermes macOS host

Use the LaunchAgent paths from `docs/hermes-setup.md`:

```sh
tail -f /usr/local/var/log/hermes/stdout.log
tail -f /usr/local/var/log/hermes/stderr.log
launchctl print gui/$(id -u)/com.example.bimp.hermes
```

## E2E QA evidence workflow

The local QA scripts write immutable, timestamped evidence under `.omo/evidence/` by default. Override with `BIMP_EVIDENCE_DIR` when evidence must live outside the repo.

### Golden path: iMessage-to-feedback loop

The E2E runner uses `fixtures/e2e-imessage-feedback-loop.json` and simulates the caregiver flow:

1. Backend health check.
2. Simulated Hermes upload-link request.
3. Fixture media upload.
4. Review page rendering with a generated review token.
5. Feedback submission with the feedback token emitted by the review page.

Run:

```sh
export BIMP_BASE_URL="${BIMP_INTERNAL_BASE_URL:-http://127.0.0.1:8080}"
export BIMP_TOKEN_SECRET="REPLACE_WITH_LOCAL_TOKEN_SECRET"
scripts/qa/e2e-local.sh
```

Evidence directory shape:

```text
.omo/evidence/e2e-local-YYYYMMDDTHHMMSSZ/
├── metadata.json
├── 01-health.response
├── 02-upload-link.response
├── 02-upload-link.body.json
├── 03-upload.response
├── 04-review.token
├── 04-review.response
├── 04-review.html
├── 05-feedback.token
├── 06-feedback.response
└── summary.json
```

### Failure suite

The failure runner uses `fixtures/failure-suite.json` and covers:

- invalid sender
- expired token
- unsupported file
- provider failure
- backend unavailable

Run:

```sh
export BIMP_BASE_URL="${BIMP_INTERNAL_BASE_URL:-http://127.0.0.1:8080}"
export BIMP_TOKEN_SECRET="REPLACE_WITH_LOCAL_TOKEN_SECRET"
export BIMP_HERMES_BASE_URL="http://127.0.0.1:8090" # optional live Hermes bridge URL
export BIMP_HERMES_SHARED_SECRET="REPLACE_WITH_LOCAL_HERMES_SECRET"
scripts/qa/failure-suite.sh
```

If `BIMP_HERMES_BASE_URL` is unset, the invalid-sender case is recorded as fixture-documented because the backend API and Hermes bridge have separate HTTP surfaces. Set it for live Hermes middleware evidence.

## Backup

Backups capture Postgres and MinIO object data into a host path outside the repo.

```sh
export BIMP_BACKUP_DIR="/var/backups/bimp"
scripts/backup.sh
```

Expected output is a timestamped directory:

```text
/var/backups/bimp/YYYYMMDDTHHMMSSZ/
├── postgres.sql
└── minio/
```

Backup checklist:

- `BIMP_BACKUP_DIR` is absolute and outside the repository.
- `pg_dump` and `mc` are installed on the operator host.
- Backup directory permissions are restricted to the operator/service account.
- Backup completion path is recorded in the change ticket or QA evidence summary.

## Restore

Restore from a specific backup directory:

```sh
export BIMP_RESTORE_DIR="/var/backups/bimp/YYYYMMDDTHHMMSSZ"
scripts/restore.sh
```

Restore checklist:

- Stop write traffic first: scale backend down and stop Hermes.
- Confirm `postgres.sql` and `minio/` exist under `BIMP_RESTORE_DIR`.
- Run `scripts/restore.sh` from a host that has `psql` and `mc`.
- Restart backing services and backend.
- Run `/healthz`, then `scripts/qa/e2e-local.sh` against the restored environment.

## Retention

Use the retention job to prune old backup/object data without touching audit and feedback records:

```sh
scripts/retention.sh
```

Retention checklist:

- Confirm configured retention windows before every production run.
- Run retention during low-traffic windows.
- Capture retention logs in `.omo/evidence/retention-YYYYMMDDTHHMMSSZ/` or the central log system.
- Confirm audit and feedback records remain untouched after the run.

## Hermes checklist

Before enabling Hermes:

- Dedicated macOS user is logged in and Messages.app is signed into the dedicated system iCloud account.
- A manual iMessage send/receive test succeeds from Messages.app.
- Hermes executable or wrapper has Full Disk Access.
- Hermes has Automation permission for Messages.app.
- `BIMP_INTERNAL_BASE_URL`, `BIMP_HERMES_SHARED_SECRET`, `BIMP_ALLOWED_IMESSAGE_HANDLES`, and `BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER` are configured on the host.
- `BIMP_ALLOWED_IMESSAGE_HANDLES` contains only approved caregiver handles.
- Hermes has no database, MinIO, media filesystem, camera, kubeconfig, or cluster-admin access.
- LaunchAgent is loaded under the logged-in GUI user, not root.
- `launchctl print gui/$(id -u)/com.example.bimp.hermes` shows the service loaded.
- Hermes logs show authenticated requests and allowed senders only.

During incidents:

1. Stop Hermes first if the backend is unavailable or returning persistent `5xx` responses.
2. Preserve Hermes stdout/stderr logs before restarting.
3. Confirm Messages.app is still signed in and not prompting for permissions.
4. Restart Hermes with `launchctl kickstart -k gui/$(id -u)/com.example.bimp.hermes`.
5. Run the failure suite with `BIMP_HERMES_BASE_URL` set to prove invalid senders are still blocked.
