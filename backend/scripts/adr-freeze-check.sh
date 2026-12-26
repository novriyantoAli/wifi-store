#!/usr/bin/env bash
set -euo pipefail

# Enforce the ADR lifecycle: an Accepted ADR is an immutable historical record, so a
# change to one is allowed only in its metadata block (the lines above the first
# `## ` heading). A substantive change is a new ADR, and the old one gains a
# `Superseded by NNNN` status plus a cross-link.
#
# This exists because ADR 0007 was rewritten in place during a review round: the
# skill said not to, and nothing checked.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

# The comparison point: `HEAD` in the pre-commit hook (working tree vs the last
# commit), and the merge base in CI, where `HEAD` is already the branch under review.
toplevel=$(git -C "$root" rev-parse --show-toplevel)
base=${ADR_BASE:-HEAD}
changed=$(git -C "$toplevel" diff --name-only "$base" -- backend/docs/adr || true)

if [ -z "$changed" ]; then
    echo "adr-freeze-check: no ADR changes."
    exit 0
fi

REPO_ROOT="$toplevel" python3 - "$changed" <<'PY'
import os
import subprocess
import sys
from pathlib import Path

root = Path(os.environ["REPO_ROOT"])
STATUS = "status:"


def status_of(text: str) -> str:
    for line in text.splitlines():
        lowered = line.lower()
        if lowered.startswith("- **status**:"):
            return line.split(":", 1)[1].strip()
    return ""


def body_of(text: str) -> str:
    """Everything from the first `## ` heading, which is where the substance starts."""
    for index, line in enumerate(text.splitlines()):
        if line.startswith("## "):
            return "\n".join(text.splitlines()[index:])
    return ""


failed = False
for name in sys.argv[1].split():
    path = root / name
    if not path.exists():
        continue  # deleted, not edited
    previous = subprocess.run(
        ["git", "show", f"HEAD:{name}"], cwd=root, capture_output=True, text=True
    )
    if previous.returncode != 0:
        continue  # a new ADR
    before = previous.stdout
    if not status_of(before).lower().startswith("accepted"):
        continue
    after = path.read_text()
    if body_of(before) == body_of(after):
        continue
    print(
        f"{name}: an Accepted ADR was edited past its metadata block. "
        f"Accepted ADRs are immutable: write a new ADR and set this one to "
        f"`Superseded by NNNN`, or keep the change to Status/Date/Deciders/Related ADRs.",
        file=sys.stderr,
    )
    failed = True

sys.exit(1 if failed else 0)
PY
