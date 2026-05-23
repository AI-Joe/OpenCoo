#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FIXTURE="${BIMP_FAILURE_FIXTURE:-${ROOT_DIR}/fixtures/failure-suite.json}"
BASE_URL="${BIMP_BASE_URL:-http://127.0.0.1:8080}"
HERMES_BASE_URL="${BIMP_HERMES_BASE_URL:-}"
HERMES_SHARED_SECRET="${BIMP_HERMES_SHARED_SECRET:-qa-hermes-shared-secret-placeholder}"
HERMES_SENDER="${BIMP_HERMES_SENDER:-+15555550100}"
PROVIDER_HEALTH_URL="${BIMP_PROVIDER_HEALTH_URL:-http://127.0.0.1:9/healthz}"
UNAVAILABLE_URL="${BIMP_UNAVAILABLE_BACKEND_URL:-http://127.0.0.1:9/healthz}"
EVIDENCE_ROOT="${BIMP_EVIDENCE_DIR:-${ROOT_DIR}/.omo/evidence}"
RUN_ID="${BIMP_QA_RUN_ID:-$(date -u +%Y%m%dT%H%M%SZ)}"
OUT_DIR="${EVIDENCE_ROOT}/failure-suite-${RUN_ID}"

# Environment used by this suite:
#   BIMP_BASE_URL                 App base URL for /upload-links and /upload
#   BIMP_HERMES_SHARED_SECRET     Value sent as X-Hermes-Secret to Hermes-protected routes
#   BIMP_HERMES_SENDER            Allowed sender sent as X-IMessage-Sender for valid token creation
#   BIMP_POSTGRES_DSN             Optional but needed to execute the expired-token case; without it
#                                 that case is documented and skipped instead of requiring a manual token.
#   BIMP_HERMES_BASE_URL          Optional live Hermes endpoint for /commands invalid-sender coverage
#   BIMP_PROVIDER_HEALTH_URL      Optional failing provider URL, defaults to closed localhost port
#   BIMP_UNAVAILABLE_BACKEND_URL  Optional failing backend URL, defaults to closed localhost port
#   BIMP_FAILURE_FIXTURE, BIMP_EVIDENCE_DIR, BIMP_QA_RUN_ID

log() {
  printf '[failure-suite] %s\n' "$*" >&2
}

require_command() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    log "missing required command: ${name}"
    exit 1
  fi
}

status_from_response() {
  local response_file="$1"
  python3 - "$response_file" <<'PY'
import sys

print(open(sys.argv[1], encoding="utf-8").read().strip()[-3:])
PY
}

extract_json_field() {
  local file="$1"
  local field="$2"
  python3 - "$file" "$field" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    value = json.load(handle)
print(value.get(sys.argv[2], ""))
PY
}

write_response_body() {
  local response_file="$1"
  local body_file="$2"
  python3 - "${response_file}" "${body_file}" <<'PY'
import sys

data = open(sys.argv[1], encoding="utf-8").read()
open(sys.argv[2], "w", encoding="utf-8").write(data[:-4].strip() + "\n")
PY
}

extract_upload_token_from_url() {
  local upload_url="$1"
  python3 - "${upload_url}" <<'PY'
import sys
from urllib.parse import parse_qs, urlparse

values = parse_qs(urlparse(sys.argv[1]).query).get("token", [""])
print(values[0])
PY
}

token_hash() {
  local token="$1"
  python3 - "${token}" <<'PY'
import hashlib
import sys

print(hashlib.sha256(sys.argv[1].encode()).hexdigest())
PY
}

expire_upload_token() {
  local token="$1"
  local hash
  local expired_id
  hash="$(token_hash "${token}")"
  expired_id="$(psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --tuples-only --no-align --set "token_hash=${hash}" --command "
UPDATE token_records
SET expires_at = NOW() - INTERVAL '1 minute'
WHERE scope = 'upload'
  AND hash = :'token_hash'
RETURNING id;
")"
  if [[ -z "${expired_id}" ]]; then
    log "created upload token was not found in token_records for expiry"
    exit 1
  fi
}

request_upload_token() {
  local name="$1"
  local response_file="$2"
  curl -sS -w '\n%{http_code}' -X POST \
    -H "X-Hermes-Secret: ${HERMES_SHARED_SECRET}" \
    -H "X-IMessage-Sender: ${HERMES_SENDER}" \
    "${BASE_URL}/upload-links" >"${response_file}"
  local upload_link_status
  upload_link_status="$(status_from_response "${response_file}")"
  assert_status "${name}-upload-link" "${upload_link_status}" "201"
  write_response_body "${response_file}" "${response_file}.body.json"
  local token
  token="$(extract_json_field "${response_file}.body.json" token)"
  if [[ -z "${token}" ]]; then
    token="$(extract_upload_token_from_url "$(extract_json_field "${response_file}.body.json" url)")"
  fi
  if [[ -z "${token}" ]]; then
    log "${name}-upload-link response did not include an upload token"
    exit 1
  fi
  printf '%s\n' "${token}"
}

assert_status() {
  local name="$1"
  local actual="$2"
  local expected="$3"
  if [[ "${actual}" != "${expected}" ]]; then
    log "${name} expected HTTP ${expected}, got ${actual}"
    exit 1
  fi
}

assert_contains() {
  local name="$1"
  local file="$2"
  local needle="$3"
  if ! python3 - "$file" "$needle" <<'PY'
import sys

body = open(sys.argv[1], encoding="utf-8").read()
sys.exit(0 if sys.argv[2] in body else 1)
PY
  then
    log "${name} response did not contain ${needle}"
    exit 1
  fi
}

require_command curl
require_command go
require_command python3
mkdir -p "${OUT_DIR}"

cat >"${OUT_DIR}/metadata.json" <<EOF_META
{
  "run_id": "${RUN_ID}",
  "fixture": "${FIXTURE}",
  "base_url": "${BASE_URL}",
  "hermes_base_url": "${HERMES_BASE_URL}",
  "imessage_sender": "${HERMES_SENDER}",
  "provider_health_url": "${PROVIDER_HEALTH_URL}",
  "unavailable_url": "${UNAVAILABLE_URL}",
  "started_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF_META

log "capturing invalid sender failure"
if [[ -n "${HERMES_BASE_URL}" ]]; then
  # Invalid sender coverage keeps the Hermes secret correct and deliberately
  # changes only X-IMessage-Sender so the allowlist middleware returns 403.
  curl -sS -w '\n%{http_code}' -X POST \
    -H "X-Hermes-Secret: ${HERMES_SHARED_SECRET}" \
    -H 'X-IMessage-Sender: +15555550999' \
    -H 'Content-Type: application/json' \
    --data '{"command":"HELP"}' \
    "${HERMES_BASE_URL}/commands" >"${OUT_DIR}/01-invalid-sender.response"
  invalid_sender_status="$(status_from_response "${OUT_DIR}/01-invalid-sender.response")"
  assert_status invalid-sender "${invalid_sender_status}" "403"
  assert_contains invalid-sender "${OUT_DIR}/01-invalid-sender.response" "sender not allowed"
else
  cat >"${OUT_DIR}/01-invalid-sender.response" <<'EOF_INVALID_SENDER'
not-run: set BIMP_HERMES_BASE_URL and BIMP_HERMES_SHARED_SECRET to execute the live Hermes invalid-sender case. Fixture expectation is HTTP 403 with "sender not allowed".
EOF_INVALID_SENDER
fi

log "capturing expired token failure"
expired_token_status="null"
expired_token_summary="skipped-no-postgres-dsn"
if [[ -z "${BIMP_POSTGRES_DSN:-}" ]]; then
  cat >"${OUT_DIR}/02-expired-token.response" <<'EOF_EXPIRED_TOKEN'
not-run: set BIMP_POSTGRES_DSN to execute this self-contained case. The script creates a valid upload token through /upload-links, expires its token_records row, then expects /upload to return HTTP 401 with "token expired".
EOF_EXPIRED_TOKEN
else
  require_command psql
  # Token lifecycle for this case: create a real upload token through the same
  # Hermes-authenticated /upload-links API used by caregivers, expire the stored
  # token_records row by SHA-256 hash, then verify /upload rejects it.
  expired_upload_token="$(request_upload_token expired-token "${OUT_DIR}/02-expired-upload-link.response")"
  expire_upload_token "${expired_upload_token}"
  curl -sS -w '\n%{http_code}' -X POST \
    -F "token=${expired_upload_token}" \
    -F "file=@${ROOT_DIR}/fixtures/media/qa-baby-monitor-sample.mp4;type=video/mp4" \
    "${BASE_URL}/upload" >"${OUT_DIR}/02-expired-token.response"
  expired_token_status="$(status_from_response "${OUT_DIR}/02-expired-token.response")"
  assert_status expired-token "${expired_token_status}" "401"
  assert_contains expired-token "${OUT_DIR}/02-expired-token.response" "token expired"
  expired_token_summary="live"
fi

log "capturing unsupported file failure"
# /upload-links is served by the Hermes mux and requires X-Hermes-Secret plus
# X-IMessage-Sender. The token it returns is persisted in token_records, which
# TokenService.Validate requires; do not generate QA tokens locally.
valid_upload_token="$(request_upload_token unsupported-file "${OUT_DIR}/03-upload-link.response")"
curl -sS -w '\n%{http_code}' -X POST \
  -F "token=${valid_upload_token}" \
  -F "file=@${ROOT_DIR}/fixtures/media/unsupported-note.txt;type=text/plain" \
  "${BASE_URL}/upload" >"${OUT_DIR}/03-unsupported-file.response"
unsupported_file_status="$(status_from_response "${OUT_DIR}/03-unsupported-file.response")"
assert_status unsupported-file "${unsupported_file_status}" "415"
assert_contains unsupported-file "${OUT_DIR}/03-unsupported-file.response" "unsupported media type"

log "capturing provider failure"
if curl -sS --max-time 5 -w '\n%{http_code}' "${PROVIDER_HEALTH_URL}" >"${OUT_DIR}/04-provider-failure.response"; then
  provider_status="$(status_from_response "${OUT_DIR}/04-provider-failure.response")"
  if [[ "${provider_status}" =~ ^2 ]]; then
    log "provider failure expected non-2xx or connection error, got ${provider_status}"
    exit 1
  fi
else
  printf 'connection-error\n' >>"${OUT_DIR}/04-provider-failure.response"
fi

log "capturing backend unavailable failure"
if curl -sS --max-time 5 -w '\n%{http_code}' "${UNAVAILABLE_URL}" >"${OUT_DIR}/05-backend-unavailable.response"; then
  unavailable_status="$(status_from_response "${OUT_DIR}/05-backend-unavailable.response")"
  if [[ "${unavailable_status}" =~ ^2 ]]; then
    log "backend unavailable expected connection error or non-2xx, got ${unavailable_status}"
    exit 1
  fi
else
  printf 'connection-error\n' >>"${OUT_DIR}/05-backend-unavailable.response"
fi

log "capturing duplicate alert suppression coverage"
if go test ./internal/alerts -run TestEngineEvaluateSuppressesDuplicatesWithinThirtyMinutes -count=1 >"${OUT_DIR}/06-duplicate-alert-suppression.response" 2>&1; then
  duplicate_alert_suppression="passed"
else
  duplicate_alert_suppression="failed"
  log "duplicate alert suppression test failed; see ${OUT_DIR}/06-duplicate-alert-suppression.response"
  exit 1
fi

cat >"${OUT_DIR}/summary.json" <<EOF_SUMMARY
{
  "status": "passed",
  "invalid_sender": "$( [[ -n "${HERMES_BASE_URL}" ]] && printf 'live' || printf 'fixture-documented' )",
  "expired_token": "${expired_token_summary}",
  "expired_token_status": ${expired_token_status},
  "unsupported_file_status": ${unsupported_file_status},
  "provider_failure": "captured",
  "backend_unavailable": "captured",
  "duplicate_alert_suppression": "${duplicate_alert_suppression}",
  "completed_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF_SUMMARY

log "failure QA passed; evidence: ${OUT_DIR}"
