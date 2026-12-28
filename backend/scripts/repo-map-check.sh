#!/bin/bash
# Checks the REPO-MAP block in CLAUDE.md against the actual package tree and
# spec packages. Fails when a package or spec directory exists that the map
# doesn't mention, so the index agents rely on can't silently drift. Update the
# block, not this script.
set -euo pipefail
cd "$(dirname "$0")/.."

missing=0
while read -r d; do
    case "$d" in
        # Covered by a parent or wildcard line in the map.
        internal/pkg/helper/*) d='internal/pkg/helper/\*' ;;
        internal/application/*/*) continue ;;
        internal/server/api/docs) continue ;;      # generated swagger
        internal/server/grpc/proto*) continue ;;   # generated stubs
        cmd/migration/*) continue ;;
        internal/common/type/*) continue ;;
        cmd|internal|internal/common|internal/pkg|internal/application|internal/server) continue ;;
    esac
    if ! grep -q "$d" CLAUDE.md; then
        echo "REPO-MAP missing: $d"
        missing=1
    fi
done < <(find cmd infrastructure internal -type d | sort -u)

# Spec packages are listed by bare name in the `docs/specs` row; the 0000 template
# is named descriptively there, so it is skipped.
while read -r d; do
    name=$(basename "$d")
    case "$name" in 0000-*) continue ;; esac
    if ! grep -E '^docs/specs[[:space:]]*\|' CLAUDE.md | grep -q -- "$name"; then
        echo "REPO-MAP missing spec: $d"
        missing=1
    fi
done < <(find docs/specs -mindepth 1 -maxdepth 1 -type d | sort)

if [ "$missing" -ne 0 ]; then
    echo "CLAUDE.md REPO-MAP is stale — add the packages and specs above to the block."
    exit 1
fi
echo "REPO-MAP up to date."
