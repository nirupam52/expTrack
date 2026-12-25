#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

tmp=$(mktemp -d "${TMPDIR:-/tmp}/exptrack-upgrade-XXXXXXXXXX")
project=$(printf '%s' "${tmp##*/}" | tr '[:upper:]' '[:lower:]')
stack=(docker compose --env-file /dev/null -p "$project" -f compose.yaml)
java=("${stack[@]}" -f compose.java-baseline.yaml -f "$tmp/share-data.yaml")
java_image="$project-java"
cleanup() {
  local result=$?
  if (( result != 0 )); then
    "${stack[@]}" logs app postgres >&2 || true
  fi
  if ! "${stack[@]}" down --volumes --rmi local && (( result == 0 )); then
    result=1
  fi
  if docker image inspect "$java_image" >/dev/null 2>&1; then
    if ! docker image rm "$java_image" && (( result == 0 )); then
      result=1
    fi
  fi
  rm -rf -- "$tmp"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Override the Java baseline volume only for this disposable Compose project.
cat > "$tmp/share-data.yaml" <<EOF
services:
  postgres:
    volumes:
      - postgres-data:/var/lib/postgresql/data
  app:
    image: $java_image
EOF

export EXPTRACK_HTTP_PORT=0 EXPTRACK_SESSION_COOKIE_SECURE=false EXPTRACK_TRUSTED_PROXY_CIDRS=
export EXPTRACK_DATABASE_NAME=exptrack EXPTRACK_DATABASE_USERNAME=exptrack EXPTRACK_DATABASE_PASSWORD=exptrack
export CONTRACT_UPGRADE_SEED="$tmp/seed.json"

browser() (
  local stage=$1 binding
  binding=$("${stack[@]}" port app 8080)
  cd frontend
  CONTRACT_BASE_URL="http://$binding" npm exec -- playwright test \
    --config playwright.upgrade.config.ts --grep "@$stage$" --reporter line \
    --output "test-results/upgrade/$project/$stage"
)

"${java[@]}" up --build --wait --wait-timeout 120
browser seed

# Leave PostgreSQL running; change only the packaged application.
"${java[@]}" stop app
"${stack[@]}" up --build --no-deps --wait --wait-timeout 120 app
browser upgrade

"${stack[@]}" up --force-recreate --no-deps --wait --wait-timeout 120 app
browser restart
