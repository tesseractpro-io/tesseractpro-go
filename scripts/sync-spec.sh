#!/usr/bin/env bash
# Copies the API contract from a checkout of the Tesseract Pro monorepo into
# spec/ and records where it came from in spec/VERSION.
#
#   scripts/sync-spec.sh <path to monorepo checkout>
#
# The files are copied verbatim except for one transformation: entries of the
# top-level `servers` block other than the production host are removed; they
# describe local development setups that are of no use outside the monorepo.
set -euo pipefail

src=${1:?usage: scripts/sync-spec.sh <path to monorepo checkout>}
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

keep_production_servers "$src/api/openapi/v1.yaml" >"$root/spec/openapi.yaml"
keep_production_servers "$src/api/asyncapi/v1.yaml" >"$root/spec/asyncapi.yaml"

version() { awk '/^info:/ { in_info = 1; next } in_info && /^  version:/ { print $2; exit }' "$1"; }
commit=$(git -C "$src" rev-parse HEAD)

cat >"$root/spec/VERSION" <<VERSION
openapi: $(version "$root/spec/openapi.yaml")
asyncapi: $(version "$root/spec/asyncapi.yaml")
source: tesseractpro-io/tesseractpro@$commit (api/openapi/v1.yaml, api/asyncapi/v1.yaml)
transformation: servers entries other than production removed
VERSION

echo "spec synced from $commit"
