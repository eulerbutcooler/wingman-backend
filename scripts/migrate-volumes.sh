#!/usr/bin/env bash
#
# Move the AeroMentor state (Postgres + Qdrant + SeaweedFS) between machines.
#
#   export  Archive the named Docker volumes on this machine.
#   import  Replace this machine's named volumes with an archive.
#   verify  Show container status and basic health checks.
#
# The compose project name decides the volume names. This repo uses
# COMPOSE_PROJECT_NAME=backend, so the volumes are:
#   backend_postgres_data  -> /var/lib/postgresql/data
#   backend_qdrant_data    -> /qdrant/storage
#   backend_minio_data     -> /data            (SeaweedFS S3 + filer)
#
# NATS and Redis are intentionally NOT migrated. Restoring JetStream can
# replay old generation jobs, and Redis is only a cache.
#
# Usage:
#   ./scripts/migrate-volumes.sh export [archive-dir]
#   rsync -avP ./volume-backups/ user@server:/opt/aeromentor/volume-backups/
#   ./scripts/migrate-volumes.sh import [archive-dir]      # on the server
#   ./scripts/migrate-volumes.sh verify
#
# Environment:
#   COMPOSE_PROJECT_NAME           Compose project / volume prefix
#                                  (defaults to the backend directory name)
#   FORCE=1                        Skip the import confirmation prompt
#   ALPINE_IMAGE=alpine:3.20       Helper image used for tar
#
# IMPORTANT:
#   - Stop the backend and RAGPy processes before export so nothing writes
#     while the volumes are being archived.
#   - Use the same Postgres, Qdrant and SeaweedFS image versions on both
#     machines. The local stack is:
#       postgres:15-alpine
#       qdrant/qdrant v1.20.0 (digest sha256:9bfc89f9914fc14876a88c05270685921a55b8877b254a98bcc1cc2f0a424cd2)
#       chrislusf/seaweedfs:4.50
#   - The server's .env must point at its own Postgres/Qdrant/S3 endpoints.
#     For browser-facing files, MINIO_ENDPOINT must be a public S3 URL, not
#     localhost.

set -euo pipefail

cd "$(dirname "$0")/.."

MODE="${1:-}"
ARCHIVE_DIR="${2:-./volume-backups}"
PROJECT="${COMPOSE_PROJECT_NAME:-$(basename "$PWD")}"
ALPINE_IMAGE="${ALPINE_IMAGE:-alpine:3.20}"

# Only the state that contains generated content.
VOLUMES=(postgres_data qdrant_data minio_data)

# Set VOLUMES_OVERRIDE="postgres_data qdrant_data minio_data nats_data redis_data"
# if you really want to move NATS/Redis too.
if [[ -n "${VOLUMES_OVERRIDE:-}" ]]; then
  read -r -a VOLUMES <<<"$VOLUMES_OVERRIDE"
fi

COMPOSE=(docker compose -p "$PROJECT")

log() { printf '\n==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

usage() {
  sed -n '2,45p' "$0" | sed 's/^# \{0,1\}//'
}

volume_exists() {
  docker volume inspect "$1" >/dev/null 2>&1
}

archive_volume() {
  local full="$1" name="$2" dest="$3"
  log "Archiving $full"
  docker run --rm \
    -v "${full}:/data:ro" \
    -v "${dest}:/backup" \
    "$ALPINE_IMAGE" \
    sh -ec "tar czf /backup/${name}.tar.gz -C /data ."
}

restore_volume() {
  local full="$1" name="$2" src="$3"
  log "Restoring $full"
  docker run --rm \
    -v "${full}:/data" \
    -v "${src}:/backup:ro" \
    "$ALPINE_IMAGE" \
    sh -ec "find /data -mindepth 1 -maxdepth 1 -exec rm -rf {} +; tar xzf /backup/${name}.tar.gz -C /data --numeric-owner"
}

export_volumes() {
  mkdir -p "$ARCHIVE_DIR"
  local dir
  dir="$(cd "$ARCHIVE_DIR" && pwd)"

  log "Stopping compose project '$PROJECT'"
  "${COMPOSE[@]}" stop || true

  for vol in "${VOLUMES[@]}"; do
    local full="${PROJECT}_${vol}"
    volume_exists "$full" || die "volume $full not found"
    archive_volume "$full" "$vol" "$dir"
  done

  {
    echo "created=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "project=$PROJECT"
    echo "source_host=$(hostname)"
    echo "volumes=${VOLUMES[*]}"
    echo
    "${COMPOSE[@]}" images || true
  } >"$dir/manifest.txt"

  (cd "$dir" && sha256sum ./*.tar.gz >SHA256SUMS)

  log "Restarting compose project '$PROJECT'"
  "${COMPOSE[@]}" up -d

  log "Export complete: $dir"
  printf 'Copy it with:\n  rsync -avP "%s/" user@server:/opt/aeromentor/volume-backups/\n' "$dir"
}

import_volumes() {
  local dir
  dir="$(cd "$ARCHIVE_DIR" && pwd)" || die "archive directory not found: $ARCHIVE_DIR"

  for vol in "${VOLUMES[@]}"; do
    [[ -f "$dir/${vol}.tar.gz" ]] || die "missing $dir/${vol}.tar.gz"
  done

  if [[ -f "$dir/SHA256SUMS" ]]; then
    log "Checking archive checksums"
    (cd "$dir" && sha256sum -c SHA256SUMS)
  fi

  if [[ "${FORCE:-0}" != "1" ]]; then
    printf 'This will REPLACE the %s volumes on %s. Continue? [y/N] ' "$PROJECT" "$(hostname)"
    read -r answer
    [[ "$answer" == "y" || "$answer" == "Y" ]] || exit 1
  fi

  log "Stopping compose project '$PROJECT'"
  "${COMPOSE[@]}" stop || true

  local pre="$dir/pre-import-$(date +%Y%m%d-%H%M%S)"
  mkdir -p "$pre"

  for vol in "${VOLUMES[@]}"; do
    local full="${PROJECT}_${vol}"
    if volume_exists "$full"; then
      log "Backing up existing $full to $pre"
      archive_volume "$full" "$vol" "$pre"
    else
      docker volume create "$full" >/dev/null
    fi
  done

  for vol in "${VOLUMES[@]}"; do
    restore_volume "${PROJECT}_${vol}" "$vol" "$dir"
  done

  log "Starting compose project '$PROJECT'"
  "${COMPOSE[@]}" up -d

  log "Import complete. Previous volumes are in $pre"
  printf 'Run "%s verify" after the services are healthy.\n' "$0"
}

verify_stack() {
  "${COMPOSE[@]}" ps
  printf '\nQdrant collections: '
  curl -fsS --max-time 5 http://127.0.0.1:6333/collections 2>/dev/null || echo "(unreachable)"
  printf '\nPostgres: '
  "${COMPOSE[@]}" exec -T postgres pg_isready -U aeromentor -d aeromentor 2>/dev/null || echo "(unreachable)"
  printf 'SeaweedFS S3: '
  curl -fsS -o /dev/null -w '%{http_code}\n' --max-time 5 http://127.0.0.1:9000/ 2>/dev/null || echo "(unreachable)"
}

case "$MODE" in
  export) export_volumes ;;
  import) import_volumes ;;
  verify) verify_stack ;;
  *) usage; exit 1 ;;
esac
