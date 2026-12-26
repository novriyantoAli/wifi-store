#!/usr/bin/env bash
set -euo pipefail

# Validate GLOSSARY.md: every term a definition cross-references in bold must have its
# own entry, so a reader (or an agent) following the reference lands somewhere.
# `**Final Price**` used inside **Margin** while no `**Final Price**:` entry existed is
# the case this check is for.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

GLOSSARY="$root/../GLOSSARY.md" python3 - <<'PY'
import os
import re
import sys
from pathlib import Path

path = Path(os.environ["GLOSSARY"])
if not path.exists():
    print(f"glossary-check: {path} not found", file=sys.stderr)
    sys.exit(1)

text = path.read_text()

# An entry is one line: `**Term**:` followed by its definition. A definition may bold
# several words in one sentence, so the term itself may not contain `*`.
ENTRY = re.compile(r"^\*\*([^*\n]+)\*\*:\s*$", re.MULTILINE)
BOLD = re.compile(r"\*\*([^*\n]+)\*\*")

entries = {match.group(1).strip() for match in ENTRY.finditer(text)}


def resolved(name: str) -> bool:
    """A reference resolves to an entry, allowing the plural the prose uses."""
    if name in entries:
        return True
    return name.endswith("s") and name[:-1] in entries


unresolved = []
for match in ENTRY.finditer(text):
    term = match.group(1).strip()
    end = ENTRY.search(text, match.end())
    body = text[match.end():end.start() if end else len(text)]
    # An `_Avoid_:` line lists the words not to use, so its bold text is not a link.
    body = "\n".join(
        line for line in body.splitlines() if not line.lstrip().startswith("_Avoid_")
    )
    for found in BOLD.findall(body):
        name = found.strip()
        if name != term and not resolved(name):
            unresolved.append((term, name))

for term, missing in sorted(set(unresolved)):
    print(
        f"GLOSSARY.md: **{term}** references **{missing}**, which has no entry. "
        f"Add the entry or unbold the reference.",
        file=sys.stderr,
    )

print(
    f"glossary-check: {len(entries)} entr{'y' if len(entries) == 1 else 'ies'}, "
    f"{len(set(unresolved))} unresolved reference{'s' if len(set(unresolved)) != 1 else ''}"
)
sys.exit(1 if unresolved else 0)
PY
