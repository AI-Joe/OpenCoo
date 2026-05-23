#!/usr/bin/env bash
set -Eeuo pipefail

log() {
  printf '[scope-check] %s\n' "$*" >&2
}

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${repo_root}"

pattern="Next\\.js|Telegram|BlueBubbles|NATS|MQTT|Raspberry[[:space:]-]*Pi|remote[[:space:]_-]*raw[[:space:]_-]*media|raw[[:space:]_-]*media[[:space:]_-]*(url|endpoint|host)|https?://[^[:space:]\"'<>]+/(raw|media|clips?)"

matches="$({ grep -RInE \
  --exclude-dir=.git \
  --exclude-dir=.playwright-mcp \
  --exclude-dir=.omo \
  --exclude-dir=docs \
  --exclude=scripts/scope-check.sh \
  --exclude='*_test.go' \
  --exclude='*.sum' \
  --exclude='*.mod' \
  "${pattern}" . || true; } | grep -v '^./scripts/scope-check\.sh:' || true)"

if [[ -n "${matches}" ]]; then
  log 'forbidden out-of-scope system references found:'
  printf '%s\n' "${matches}" >&2
  exit 1
fi

log 'scope compliance passed'
