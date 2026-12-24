#!/usr/bin/env bash
set -euo pipefail

# Validate the spec task packages: completion state, evidence references, and
# the commits they cite. The check is deterministic so a bulk edit that flips
# every task to "Complete" (or drops an evidence row) fails here, not in review.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

REPO_ROOT="$root" python3 - <<'PY'
import os
import re
import subprocess
import sys
from pathlib import Path

root = Path(os.environ["REPO_ROOT"])
specs = sorted((root / "docs" / "specs").glob("*/tasks.md"))
if not specs:
    print("spec-tasks-check: no docs/specs/*/tasks.md found", file=sys.stderr)
    sys.exit(1)

TASK_HEADER = re.compile(r"^- \[([ x])\] `(T-\d{3})`")
EVIDENCE_ROW = re.compile(r"^\| `(E-\d{2})` \|")
EVIDENCE_REF = re.compile(r"\b(E-\d{2})\b")
BACKTICKED_COMMIT = re.compile(r"`([0-9a-f]{7,40})`")
STATUS = re.compile(r"Status:\s*([^\n·]+)")

failed = False
checked_specs = 0
checked_tasks = 0
checked_evidence = 0


def fail(path: Path, message: str) -> None:
    global failed
    failed = True
    print(f"{path.relative_to(root)}: {message}", file=sys.stderr)


def commit_exists(sha: str) -> bool:
    result = subprocess.run(
        ["git", "cat-file", "-e", f"{sha}^{{commit}}"],
        cwd=root,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    return result.returncode == 0


def task_blocks(lines: list[str]) -> list[dict]:
    tasks: list[dict] = []
    current: dict | None = None
    for line in lines:
        match = TASK_HEADER.match(line)
        if match:
            if current is not None:
                tasks.append(current)
            current = {
                "checked": match.group(1) == "x",
                "id": match.group(2),
                "lines": [],
            }
            continue
        if current is not None:
            current["lines"].append(line)
    if current is not None:
        tasks.append(current)
    return tasks


for path in specs:
    # The 0000 package is the empty authoring template, not a finished task plan.
    if path.parent.name.startswith("0000-"):
        continue
    checked_specs += 1

    text = path.read_text()
    lines = text.splitlines()
    tasks = task_blocks(lines)
    if not tasks:
        fail(path, "no task blocks found")
        continue

    for task in tasks:
        checked_tasks += 1
        block = "\n".join(task["lines"])
        statuses = [s.strip() for s in STATUS.findall(block)]
        complete = any(s.startswith("Complete") for s in statuses)
        standard_evidence = "Completion evidence:" in block

        if task["checked"] and standard_evidence and not complete:
            fail(path, f"{task['id']} is checked but has no 'Status: Complete'")
        if not task["checked"] and complete:
            fail(path, f"{task['id']} is unchecked but claims 'Status: Complete'")

        if not task["checked"]:
            continue

        # Validate cited commits when the task records them. Older task plans
        # predate the PR/commit convention, so its absence is not an error.
        pr_line = re.search(r"^\s*- PR/commit:\s*(.+)$", block, re.MULTILINE)
        if pr_line is not None:
            for sha in BACKTICKED_COMMIT.findall(pr_line.group(1)):
                if not commit_exists(sha):
                    fail(path, f"{task['id']} cites unknown commit {sha}")

    evidence_start = None
    for i, line in enumerate(lines):
        if line.strip() == "## Evidence Log":
            evidence_start = i + 1
            break
    if evidence_start is None:
        fail(path, "missing '## Evidence Log' section")
        continue

    evidence_lines = []
    for line in lines[evidence_start:]:
        if line.startswith("## "):
            break
        evidence_lines.append(line)

    defined = {}
    for line in evidence_lines:
        match = EVIDENCE_ROW.match(line)
        if match:
            defined[match.group(1)] = line

    for reference in sorted(set(EVIDENCE_REF.findall(text))):
        if reference not in defined:
            fail(path, f"references {reference} but the Evidence Log has no row for it")

    for evidence_id, line in sorted(defined.items()):
        checked_evidence += 1
        columns = [column.strip() for column in line.strip().strip("|").split("|")]
        if len(columns) < 4:
            fail(path, f"{evidence_id} row is malformed (want ID | Command | Commit | Result)")
            continue
        commits = BACKTICKED_COMMIT.findall(columns[2])
        if not commits:
            fail(
                path,
                f"{evidence_id} row cites no commit. Commit the implementation first, then cite "
                f"that SHA here — a placeholder never has to exist, so there is no second 'pin' "
                f"commit unless you rewrite the previous one with 'git commit --amend'.",
            )
            continue
        for sha in commits:
            if not commit_exists(sha):
                fail(path, f"{evidence_id} cites unknown commit {sha}")

print(
    f"spec-tasks-check: {checked_tasks} task(s) and {checked_evidence} evidence row(s) "
    f"across {checked_specs} spec(s)"
)
sys.exit(1 if failed else 0)
PY
