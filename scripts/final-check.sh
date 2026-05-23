#!/usr/bin/env bash
set -Eeuo pipefail

log() {
  printf '[final-check] %s\n' "$*" >&2
}

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${repo_root}"

log 'running scope compliance check'
./scripts/scope-check.sh

log 'running go tests'
go test ./...

log 'installing Go packages'
go install ./...

log 'final verification passed'
