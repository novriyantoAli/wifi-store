#!/usr/bin/env bash
set -euo pipefail

# Validate GLOSSARY.md: every term a definition cross-references in bold must have its
# own entry, so a reader (or an agent) following the reference lands somewhere.
# `**Final Price**` used inside **Margin** while no `**Final Price**:` entry existed is
# the case this check is for.
#
# It also compares a closed vocabulary against the entry that owns it. A Go const block
# marked `// glossary: **Term**` must name every one of its string values in that entry:
# **Portal Runtime** described three environments while `portals.Runtime` declared five,
# and the two unnamed ones decided `handoff_allowed` for real devices.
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

# Every entry's body, so a vocabulary check can look inside the term that owns it.
bodies: dict[str, str] = {}
for match in ENTRY.finditer(text):
    end = ENTRY.search(text, match.end())
    bodies[match.group(1).strip()] = text[match.end():end.start() if end else len(text)]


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

# A closed vocabulary spells out its values in the entry that owns it: a page branches on
# the strings, and a prose category does not tell a reader which strings exist.
ANNOTATION = re.compile(r"^\s*//\s*glossary:\s*\*\*([^*\n]+)\*\*\s*$")
VALUE = re.compile(r'=\s*"([^"]+)"')


def vocabulary_drift(go_file: Path):
    """Values a marked const block declares that its entry never names."""
    lines = go_file.read_text().splitlines()
    for index, line in enumerate(lines):
        marked = ANNOTATION.match(line)
        if marked is None:
            continue
        term = marked.group(1).strip()
        body = bodies.get(term)
        if body is None:
            yield go_file, term, f"no **{term}** entry"
            continue
        values: list[str] = []
        inside = False
        for follow in lines[index + 1:]:
            stripped = follow.strip()
            if not inside:
                if stripped.startswith("const (") or stripped == "const (":
                    inside = True
                elif stripped.startswith("const "):
                    values += VALUE.findall(follow)
                    break
                continue
            if stripped.startswith(")"):
                break
            values += VALUE.findall(follow)
        if not values:
            yield go_file, term, "no string values found below the mark"
            continue
        for value in values:
            if f"`{value}`" not in body:
                yield go_file, term, value


vocabulary = []
for source in sorted(Path("internal").rglob("*.go")):
    vocabulary += list(vocabulary_drift(source))

for source, term, problem in vocabulary:
    print(
        f"{source}: `{term}` entry does not name `{problem}`. "
        f"List every value of the closed vocabulary in **{term}**.",
        file=sys.stderr,
    )

print(
    f"glossary-check: {len(entries)} entr{'y' if len(entries) == 1 else 'ies'}, "
    f"{len(set(unresolved))} unresolved reference{'s' if len(set(unresolved)) != 1 else ''}, "
    f"{len(vocabulary)} vocabulary drift{'s' if len(vocabulary) != 1 else ''}"
)
sys.exit(1 if unresolved or vocabulary else 0)
PY
