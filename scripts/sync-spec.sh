#!/usr/bin/env bash
# Copies the API contract into spec/ and records where it came from in
# spec/VERSION. The source is either a checkout of the Tesseract Pro monorepo
# or the base URL the API publishes its contract under:
#
#   scripts/sync-spec.sh <path to monorepo checkout>
#   scripts/sync-spec.sh https://api.tesseractpro.io/v1
#
# The files are copied verbatim except for one transformation: entries of the
# top-level `servers` block other than the production host are removed; they
# describe local development setups that are of no use outside the monorepo.
set -euo pipefail

src=${1:?usage: scripts/sync-spec.sh <path to monorepo checkout | published base URL>}
root=$(cd "$(dirname "$0")/.." && pwd)
prod_host='api.tesseractpro.io'

# keep_production_servers keeps only the entries of the top-level `servers:` block
# that mention the production host. Entries start at an indent of two
# spaces (a list item in OpenAPI, a map key in AsyncAPI).
keep_production_servers() {
  awk -v host="$prod_host" '
    function flush() { if (buf != "" && index(buf, host) > 0) printf "%s", buf; buf = "" }
    /^servers:/ { in_servers = 1; print; next }
    in_servers && /^[^ ]/ { flush(); in_servers = 0 }
    in_servers && /^$/ { flush(); print; next }
    in_servers {
      if ($0 ~ /^  [^ ]/) flush()
      buf = buf $0 "\n"
      next
    }
    { print }
    END { flush() }
  ' "$1"
}

case $src in
https://*)
  base=${src%/}
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL --retry 3 -o "$tmp/openapi.yaml" "$base/openapi.yaml"
  curl -fsSL --retry 3 -o "$tmp/asyncapi.yaml" "$base/asyncapi.yaml"
  openapi_src=$tmp/openapi.yaml
  asyncapi_src=$tmp/asyncapi.yaml
  source="$base (openapi.yaml, asyncapi.yaml)"
  ;;
*)
  openapi_src=$src/api/openapi/v1.yaml
  asyncapi_src=$src/api/asyncapi/v1.yaml
  source="tesseractpro-io/tesseractpro@$(git -C "$src" rev-parse HEAD) (api/openapi/v1.yaml, api/asyncapi/v1.yaml)"
  ;;
esac

grep -q '^openapi: 3\.' "$openapi_src" || { echo "$openapi_src is not an OpenAPI 3 document" >&2; exit 1; }
grep -q '^asyncapi: 3\.' "$asyncapi_src" || { echo "$asyncapi_src is not an AsyncAPI 3 document" >&2; exit 1; }

keep_production_servers "$openapi_src" >"$root/spec/openapi.yaml"
keep_production_servers "$asyncapi_src" >"$root/spec/asyncapi.yaml"

version() { awk '/^info:/ { in_info = 1; next } in_info && /^  version:/ { print $2; exit }' "$1"; }

cat >"$root/spec/VERSION" <<VERSION
openapi: $(version "$root/spec/openapi.yaml")
asyncapi: $(version "$root/spec/asyncapi.yaml")
source: $source
transformation: servers entries other than production removed
VERSION

echo "spec synced from $source"
