#!/usr/bin/env bash
set -euo pipefail

# Checks the hotspot templates' JavaScript: every script must parse, and the
# portal client's behaviour tests must pass. The templates are static assets with
# no build step, so this is the only mechanical gate on them; `node --check`
# catches the stray-token splice errors a scripted edit leaves behind.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$root"

if ! command -v node >/dev/null 2>&1; then
    echo "portal-check: node is required (the portal client tests run on it)." >&2
    exit 1
fi

failed=0
count=0
while IFS= read -r file; do
    count=$((count + 1))
    if ! node --check "$file" >/dev/null 2>&1; then
        node --check "$file" >&2 || true
        failed=1
    fi
done < <(find KOPINETGO-2024 -type f -name '*.js' | sort)

if [ "$failed" -ne 0 ]; then
    echo "portal-check: fix the JavaScript syntax errors above." >&2
    exit 1
fi

node KOPINETGO-2024/test/voucher-client.test.js
echo "portal-check: $count template scripts parse; client tests pass."
