#!/usr/bin/env bash
set -Eeuo pipefail

log() {
  printf '[retention] %s\n' "$*" >&2
}

require_env() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    log "missing required environment variable: ${name}"
    exit 1
  fi
}

require_command() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    log "missing required command: ${name}"
    exit 1
  fi
}

require_env BIMP_POSTGRES_DSN
require_env BIMP_MINIO_ENDPOINT
require_env BIMP_MINIO_ACCESS_KEY
require_env BIMP_MINIO_SECRET_KEY
require_env BIMP_MINIO_BUCKET
require_command psql
require_command mc

alias_name="${BIMP_MINIO_ALIAS:-bimp-retention}"
scheme="${BIMP_MINIO_SCHEME:-http}"

log "configuring MinIO alias ${alias_name} for ${BIMP_MINIO_ENDPOINT}"
mc alias set "${alias_name}" "${scheme}://${BIMP_MINIO_ENDPOINT}" "${BIMP_MINIO_ACCESS_KEY}" "${BIMP_MINIO_SECRET_KEY}" >/dev/null

log "deleting raw clip objects older than 30 days"
while IFS= read -r object_key; do
  if [[ -z "${object_key}" ]]; then
    continue
  fi
  log "deleting MinIO object ${BIMP_MINIO_BUCKET}/${object_key}"
  mc rm "${alias_name}/${BIMP_MINIO_BUCKET}/${object_key}"
done < <(psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --tuples-only --no-align --command "
  SELECT object_key
  FROM clips
  WHERE deleted_at IS NULL
    AND created_at < NOW() - INTERVAL '30 days';
")

log "marking raw clips older than 30 days as deleted"
psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --command "
  UPDATE clips
  SET deleted_at = COALESCE(deleted_at, NOW()), updated_at = NOW()
  WHERE deleted_at IS NULL
    AND created_at < NOW() - INTERVAL '30 days';
"

log "deleting failed upload MinIO objects older than 24 hours"
while IFS= read -r object_key; do
  if [[ -z "${object_key}" ]]; then
    continue
  fi
  log "deleting failed upload MinIO object ${BIMP_MINIO_BUCKET}/${object_key}"
  mc rm "${alias_name}/${BIMP_MINIO_BUCKET}/${object_key}"
done < <(psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --tuples-only --no-align --command "
  SELECT c.object_key
  FROM uploads u
  JOIN clips c ON c.id = u.clip_id
  WHERE u.status IN ('failed', 'partial')
    AND u.updated_at < NOW() - INTERVAL '24 hours';
")

log "deleting failed uploads older than 24 hours"
psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --command "
  DELETE FROM uploads
  WHERE status IN ('failed', 'partial')
    AND updated_at < NOW() - INTERVAL '24 hours';
"

log "deleting analysis metadata older than 365 days"
psql "${BIMP_POSTGRES_DSN}" --set ON_ERROR_STOP=on --command "
  DELETE FROM analyses
  WHERE created_at < NOW() - INTERVAL '365 days';
"

log "retention complete; audit and feedback records were not touched"
