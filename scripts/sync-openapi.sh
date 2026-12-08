#!/usr/bin/env sh
# Copies the Merchant API contract from a monorepo checkout. Run it, then
# `go test ./...`: contract_test.go fails where the SDK no longer matches.
set -eu
src="${1:-../zeny-monorepo}/apps/backend/gen/openapi/merchant.v1.json"
cp "$src" "$(dirname "$0")/../openapi/merchant.v1.json"
echo "synced from $src"
