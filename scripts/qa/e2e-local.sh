#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FIXTURE="${BIMP_E2E_FIXTURE:-${ROOT_DIR}/fixtures/e2e-imessage-feedback-loop.json}"
BASE_URL="${BIMP_BASE_URL:-}"
HERMES_SHARED_SECRET="${BIMP_HERMES_SHARED_SECRET:-}"
HERMES_SENDER="${BIMP_HERMES_SENDER:-}"
EVIDENCE_ROOT="${BIMP_EVIDENCE_DIR:-${ROOT_DIR}/.omo/evidence}"
RUN_ID="${BIMP_QA_RUN_ID:-$(date -u +%Y%m%dT%H%M%SZ)}"
OUT_DIR="${EVIDENCE_ROOT}/e2e-local-${RUN_ID}"

# Required external environment:
#   BIMP_BASE_URL                 Base URL for the running app, for example http://127.0.0.1:8080
#   BIMP_HERMES_SHARED_SECRET     Value sent as X-Hermes-Secret to the Hermes-protected API
#   BIMP_HERMES_SENDER            Allowed iMessage handle sent as X-IMessage-Sender
# Optional environment:
#   BIMP_POSTGRES_DSN             Used only when /upload does not return review_url; the script
#                                 then reads the app-created review URL from outbox_events.
#   BIMP_E2E_FIXTURE, BIMP_EVIDENCE_DIR, BIMP_QA_RUN_ID

log() {
  printf '[e2e-local] %s\n' "$*" >&2
}

require_command() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    log "missing required command: ${name}"
    exit 1
  fi
}

require_env() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    log "missing required environment variable: ${name}"
    exit 1
  fi
}

fixture_value() {
  local path="$1"
  python3 - "$FIXTURE" "$path" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    value = json.load(handle)
for part in sys.argv[2].split('.'):
    value = value[part]
print(value)
PY
}

status_from_response() {
  local response_file="$1"
  python3 - "$response_file" <<'PY'
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    print(handle.read().strip()[-3:])
PY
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

review_token_from_url() {
  local review_url="$1"
  python3 - "${review_url}" <<'PY'
import sys
from urllib.parse import urlparse

path = urlparse(sys.argv[1]).path.rstrip("/")
print(path.rsplit("/review/", 1)[1] if "/review/" in path else "")
PY
}

review_url_for_clip_from_db() {
  local clip_id="$1"
  if [[ -z "${BIMP_POSTGRES_DSN:-}" ]]; then
    return 1
  fi
  require_command psql
  psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --tuples-only --no-align --set "clip_id=${clip_id}" --command "
SELECT payload->>'review_url'
FROM outbox_events
WHERE event_type = 'alert.created'
  AND payload->>'clip_id' = :'clip_id'
  AND COALESCE(payload->>'review_url', '') <> ''
ORDER BY created_at DESC
LIMIT 1;
"
}

wait_for_review_url() {
  local clip_id="$1"
  local review_url=""
  local attempt
  for attempt in {1..10}; do
    review_url="$(review_url_for_clip_from_db "${clip_id}" || true)"
    if [[ -n "${review_url}" ]]; then
      printf '%s\n' "${review_url}"
      return 0
    fi
    sleep 2
  done
  return 1
}

extract_feedback_token() {
  local file="$1"
  python3 - "$file" <<'PY'
import re
import sys

html = open(sys.argv[1], encoding="utf-8").read()
match = re.search(r'/feedback/([^"\' >]+)', html)
print(match.group(1) if match else "")
PY
}

require_command curl
require_command python3
require_env BIMP_BASE_URL
require_env BIMP_HERMES_SHARED_SECRET
require_env BIMP_HERMES_SENDER
mkdir -p "${OUT_DIR}"

upload_file="${ROOT_DIR}/$(fixture_value upload.file)"
upload_content_type="$(fixture_value upload.content_type)"
feedback_code="$(fixture_value feedback.code)"
feedback_note="$(fixture_value feedback.note)"

log "writing evidence to ${OUT_DIR}"
cat >"${OUT_DIR}/metadata.json" <<EOF_META
{
  "run_id": "${RUN_ID}",
  "fixture": "${FIXTURE}",
  "base_url": "${BASE_URL}",
  "imessage_sender": "${HERMES_SENDER}",
  "started_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF_META

log "checking backend health"
curl -sS -w '\n%{http_code}' "${BASE_URL}/healthz" >"${OUT_DIR}/01-health.response"
health_status="$(status_from_response "${OUT_DIR}/01-health.response")"
assert_status health "${health_status}" "200"

log "requesting upload link as simulated Hermes caregiver"
# /upload-links is served by the Hermes mux and requires Hermes auth:
# X-Hermes-Secret must match BIMP_HERMES_SHARED_SECRET and X-IMessage-Sender
# must be an allowed handle. The returned upload token is stored in token_records;
# this script never fabricates tokens because TokenService.Validate checks both
# the HMAC and the DB hash record.
curl -sS -w '\n%{http_code}' -X POST \
  -H "X-Hermes-Secret: ${HERMES_SHARED_SECRET}" \
  -H "X-IMessage-Sender: ${HERMES_SENDER}" \
  "${BASE_URL}/upload-links" >"${OUT_DIR}/02-upload-link.response"
upload_link_status="$(status_from_response "${OUT_DIR}/02-upload-link.response")"
assert_status upload-link "${upload_link_status}" "201"
write_response_body "${OUT_DIR}/02-upload-link.response" "${OUT_DIR}/02-upload-link.body.json"
upload_token="$(extract_json_field "${OUT_DIR}/02-upload-link.body.json" token)"
upload_url="$(extract_json_field "${OUT_DIR}/02-upload-link.body.json" url)"
if [[ -z "${upload_token}" ]]; then
  upload_token="$(extract_upload_token_from_url "${upload_url}")"
fi
if [[ -z "${upload_token}" || -z "${upload_url}" ]]; then
  log "upload link response must include url and token, or url with token query param"
  exit 1
fi

log "uploading fixture media clip"
curl -sS -w '\n%{http_code}' -X POST \
  -F "token=${upload_token}" \
  -F "file=@${upload_file};type=${upload_content_type}" \
  "${upload_url}" >"${OUT_DIR}/03-upload.response"
upload_status="$(status_from_response "${OUT_DIR}/03-upload.response")"
assert_status upload "${upload_status}" "201"
write_response_body "${OUT_DIR}/03-upload.response" "${OUT_DIR}/03-upload.body.json"

log "rendering review page with app-created review token"
# The upload/processing flow creates the review token. Prefer review_url from
# the upload API response when present; older/local builds write it to the
# alert.created outbox payload, which we can read via BIMP_POSTGRES_DSN.
review_url="$(extract_json_field "${OUT_DIR}/03-upload.body.json" review_url)"
if [[ -z "${review_url}" ]]; then
  clip_id="$(extract_json_field "${OUT_DIR}/03-upload.body.json" clip_id)"
  review_url="$(wait_for_review_url "${clip_id}" || true)"
fi
review_token="$(review_token_from_url "${review_url}")"
if [[ -z "${review_token}" ]]; then
  log "could not find review_url from upload response or outbox_events; set BIMP_POSTGRES_DSN for local builds that do not return review_url"
  exit 1
fi
printf '%s\n' "${review_token}" >"${OUT_DIR}/04-review.token"
curl -sS -w '\n%{http_code}' "${BASE_URL}/review/${review_token}" >"${OUT_DIR}/04-review.response"
review_status="$(status_from_response "${OUT_DIR}/04-review.response")"
assert_status review "${review_status}" "200"
python3 - "${OUT_DIR}/04-review.response" "${OUT_DIR}/04-review.html" <<'PY'
import sys

data = open(sys.argv[1], encoding="utf-8").read()
open(sys.argv[2], "w", encoding="utf-8").write(data[:-4])
PY
feedback_token="$(extract_feedback_token "${OUT_DIR}/04-review.html")"
if [[ -z "${feedback_token}" ]]; then
  log "review page did not expose a feedback token"
  exit 1
fi
printf '%s\n' "${feedback_token}" >"${OUT_DIR}/05-feedback.token"

log "submitting caregiver feedback from review page"
curl -sS -w '\n%{http_code}' -X POST \
  --data-urlencode "code=${feedback_code}" \
  --data-urlencode "note=${feedback_note}" \
  "${BASE_URL}/feedback/${feedback_token}" >"${OUT_DIR}/06-feedback.response"
feedback_status="$(status_from_response "${OUT_DIR}/06-feedback.response")"
assert_status feedback "${feedback_status}" "201"

cat >"${OUT_DIR}/summary.json" <<EOF_SUMMARY
{
  "status": "passed",
  "health_status": ${health_status},
  "upload_link_status": ${upload_link_status},
  "upload_status": ${upload_status},
  "review_status": ${review_status},
  "feedback_status": ${feedback_status},
  "completed_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF_SUMMARY

log "E2E QA passed; evidence: ${OUT_DIR}"
