#!/usr/bin/env bash
set -euo pipefail

# Regenerate Swagger into a temporary copy of the tree and compare it with the
# committed output. The working files are restored even when the check fails, so
# a pre-commit run never leaves generated docs modified.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

if ! command -v swag >/dev/null 2>&1; then
    echo "swagger-drift-check: swag not found; run 'make swagger-tools'" >&2
    exit 1
fi

backup=$(mktemp -d)
trap 'rm -rf "$backup"' EXIT
cp -a internal/server/api/docs "$backup/docs"

restore() {
    rm -rf internal/server/api/docs
    cp -a "$backup/docs" internal/server/api/docs
}
trap 'restore; rm -rf "$backup"' EXIT

swag init -g cmd/api/main.go -o internal/server/api/docs >/dev/null

if ! diff -ru "$backup/docs" internal/server/api/docs; then
    echo "swagger-drift-check: generated docs differ — run 'make swagger-gen' and commit." >&2
    exit 1
fi

echo "swagger-drift-check: generated docs up to date."
