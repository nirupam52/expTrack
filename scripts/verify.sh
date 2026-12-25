#!/usr/bin/env bash
set -euo pipefail

runtime=${1-go}
if (( $# > 1 )) || [[ "$runtime" != go && "$runtime" != java ]]; then
  printf 'Usage: bash scripts/verify.sh [go|java]\n' >&2
  exit 2
fi
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

tmp=$(mktemp -d "${TMPDIR:-/tmp}/exptrack-verify-XXXXXXXXXX")
project=$(printf '%s' "${tmp##*/}" | tr '[:upper:]' '[:lower:]')
stack=(docker compose --env-file /dev/null -p "$project" -f compose.yaml)
if [[ "$runtime" == java ]]; then
  stack+=(-f compose.java-baseline.yaml)
fi
cleanup() {
  local result=$?
  if (( result != 0 )); then
    "${stack[@]}" logs app postgres >&2 || true
  fi
  if ! "${stack[@]}" down --volumes --rmi local && (( result == 0 )); then
    result=1
  fi
  rm -rf -- "$tmp"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export EXPTRACK_HTTP_PORT=0 EXPTRACK_SESSION_COOKIE_SECURE=false EXPTRACK_TRUSTED_PROXY_CIDRS=
export EXPTRACK_DATABASE_NAME=exptrack EXPTRACK_DATABASE_USERNAME=exptrack EXPTRACK_DATABASE_PASSWORD=exptrack
# Exercise overlapping sign-ins with one password worker.
export GOMAXPROCS=1
"${stack[@]}" up --build --wait --wait-timeout 120
binding=$("${stack[@]}" port app 8080)
export CONTRACT_BASE_URL="http://$binding"

if [[ "$runtime" == go ]]; then
  container_id=$("${stack[@]}" ps -q app)
  hardening=$(docker inspect --format '
    {{- $dropAll := false -}}
    {{- range .HostConfig.CapDrop }}{{ if eq . "ALL" }}{{ $dropAll = true }}{{ end }}{{ end -}}
    {{- $noNew := false -}}
    {{- range .HostConfig.SecurityOpt }}{{ if eq . "no-new-privileges:true" }}{{ $noNew = true }}{{ end }}{{ end -}}
    {{- .Config.User }} {{ .HostConfig.ReadonlyRootfs }} {{ $dropAll }} {{ $noNew }}' "$container_id")
  test "$hardening" = '10001:10001 true true true'
  curl -fsS "$CONTRACT_BASE_URL/" -o "$tmp/index.html"
  asset=$(grep -oE '/_app/immutable/[^"[:space:]]+\.js' "$tmp/index.html" | sed -n '1p')
  test -n "$asset"
  test "$(curl -sS -o /dev/null -w '%{http_code}' "$CONTRACT_BASE_URL${asset%/*}/")" = 404
  curl -fsS "$CONTRACT_BASE_URL$asset" -D "$tmp/headers" -o "$tmp/app.js"
  test -s "$tmp/app.js"
  grep -qiE '^Content-Type: (text|application)/javascript' "$tmp/headers"
  grep -qi '^Cache-Control: public, max-age=31536000, immutable' "$tmp/headers"
  docker build --target go-build --iidfile "$tmp/go-test-image" .
  docker run --rm --network "${project}_default" -e CGO_ENABLED=0 \
    -e EXPTRACK_TEST_URL=http://app:8080 \
    -e "EXPTRACK_TEST_DATABASE_URL=postgresql://$EXPTRACK_DATABASE_USERNAME:$EXPTRACK_DATABASE_PASSWORD@postgres:5432/$EXPTRACK_DATABASE_NAME?sslmode=disable" \
    "$(<"$tmp/go-test-image")" sh -ec 'test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...'
fi

reporter=()
if [[ -n "${PLAYWRIGHT_JSON_OUTPUT_FILE:-}" ]]; then
  reporter=(-- --reporter=line,json)
fi
npm --prefix frontend run test:contract "${reporter[@]}"
