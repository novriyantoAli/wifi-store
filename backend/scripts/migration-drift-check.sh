#!/usr/bin/env bash
set -euo pipefail

# Fail when the committed Atlas migrations no longer describe the registered
# GORM entities. A unique check name keeps this run from colliding with real
# migrations (or a previous check), and the trap removes whatever it generated.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

name="drift_check_$$"
cleanup() {
    rm -f migrations/*_"${name}".up.sql migrations/*_"${name}".down.sql
}
trap cleanup EXIT

args=(-diff -name="$name")
if [[ -n "${MIGRATION_DEV_DSN:-}" ]]; then
    args+=(-dev="$MIGRATION_DEV_DSN")
fi

set +e
output=$(go run ./cmd/migration "${args[@]}" 2>&1)
status=$?
set -e
printf '%s\n' "$output"

if ((status != 0)); then
    echo "migration-drift-check: migration diff command failed" >&2
    exit 1
fi

if compgen -G "migrations/*_${name}.up.sql" >/dev/null ||
    compgen -G "migrations/*_${name}.down.sql" >/dev/null; then
    echo "--- drift detected: regenerate with 'make migrate-diff NAME=...' ---" >&2
    for file in migrations/*_"${name}".*.sql; do
        [[ -e "$file" ]] || continue
        echo "== $file" >&2
        cat "$file" >&2
    done
    exit 1
fi

echo "migration-drift-check: committed migrations match the registered entities."
