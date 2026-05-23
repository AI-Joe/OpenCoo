#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="${ROOT_DIR}/docker-compose.yml"
SERVICES=(postgres minio)

log() {
  printf '[local-dev] %s\n' "$*" >&2
}

require_command() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    log "missing required command: ${name}"
    exit 1
  fi
}

detect_compose() {
  require_command docker

  if ! docker info >/dev/null 2>&1; then
    log 'Docker is not available. Start Docker and try again.'
    exit 1
  fi

  if docker compose version >/dev/null 2>&1; then
    COMPOSE=(docker compose -f "${COMPOSE_FILE}")
    return
  fi

  if command -v docker-compose >/dev/null 2>&1; then
    COMPOSE=(docker-compose -f "${COMPOSE_FILE}")
    return
  fi

  log 'Docker Compose is not available. Install the docker compose plugin or docker-compose.'
  exit 1
}

container_id() {
  "${COMPOSE[@]}" ps -q "$1"
}

health_status() {
  local service="$1"
  local id
  id="$(container_id "${service}")"
  if [[ -z "${id}" ]]; then
    printf 'missing\n'
    return
  fi
  docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "${id}"
}

wait_for_service() {
  local service="$1"
  local attempts=60
  local status

  for ((i = 1; i <= attempts; i++)); do
    status="$(health_status "${service}")"
    if [[ "${status}" == "healthy" ]]; then
      log "${service} is healthy"
      return
    fi
    if [[ "${status}" == "unhealthy" ]]; then
      log "${service} reported unhealthy"
      "${COMPOSE[@]}" logs "${service}"
      exit 1
    fi
    sleep 2
  done

  log "timed out waiting for ${service} to become healthy"
  "${COMPOSE[@]}" ps
  exit 1
}

print_connection_info() {
  cat <<'EOF'

Local backing services are ready.

Export these placeholder local development values before starting the API or QA scripts:

  export BIMP_POSTGRES_DSN="postgres://bimp_local_user:bimp_local_password@localhost:5432/bimp?sslmode=disable"
  export BIMP_MINIO_ENDPOINT="localhost:9000"
  export BIMP_MINIO_ACCESS_KEY="bimp_local_access_key"
  export BIMP_MINIO_SECRET_KEY="bimp_local_secret_key"
  export BIMP_MINIO_BUCKET="bimp-clips"
  export BIMP_TOKEN_SECRET="REPLACE_WITH_LOCAL_TOKEN_SECRET"

Start the API in another shell, then run:

  scripts/qa/e2e-local.sh
  scripts/qa/failure-suite.sh

Stop local services with:

  scripts/local-dev.sh stop
EOF
}

start() {
  detect_compose
  log 'starting local Postgres and MinIO services'
  "${COMPOSE[@]}" up -d
  for service in "${SERVICES[@]}"; do
    wait_for_service "${service}"
  done
  print_connection_info
}

stop() {
  detect_compose
  log 'stopping local Postgres and MinIO services'
  "${COMPOSE[@]}" down
}

case "${1:-start}" in
  start)
    start
    ;;
  stop)
    stop
    ;;
  *)
    log "usage: $0 [start|stop]"
    exit 1
    ;;
esac
