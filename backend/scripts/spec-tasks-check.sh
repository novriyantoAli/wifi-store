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
COVERAGE_ROW = re.compile(r"^\| `AC-[A-Z]+-\d{3}`")
TEST_NAME = re.compile(r"\b(Test[A-Za-z0-9_]+)\b")
# `TestProviderScope_*` names a family, and a trailing `*` is not part of any test's name.
TEST_WILDCARD = re.compile(r"Test[A-Za-z0-9_]+\*")
TASKS_PIN = re.compile(r"^- \*\*(Requirements|Contract|Design) revision\*\*:\s*(\d+)", re.MULTILINE)
EVIDENCE_ROW = re.compile(r"^\| `(E-\d{2})` \|")
EVIDENCE_REF = re.compile(r"\b(E-\d{2})\b")
BACKTICKED_COMMIT = re.compile(r"`([0-9a-f]{7,40})`")
STATUS = re.compile(r"Status:\s*([^\n·]+)")
# A coverage row's test-to-round pairing: `TestX` (`E-xx`).
COVERAGE_PAIR = re.compile(r"(Test[A-Za-z0-9_]+)`?\s*\(`(E-\d{2})`\)")

SHOWN_PER_FILE = 5

findings: dict[str, list[str]] = {}
checked_specs = 0
checked_tasks = 0
checked_evidence = 0


def fail(path: Path, message: str) -> None:
    findings.setdefault(str(path.relative_to(root)), []).append(message)


def report() -> None:
    """Print the findings, capped per file.

    One line per problem is cheap to emit and expensive to read: a check that
    resolves test names can produce a hundred of them at once, which buries the
    first (usually the real) one.
    """
    total = sum(len(messages) for messages in findings.values())
    for name, messages in findings.items():
        for message in messages[:SHOWN_PER_FILE]:
            print(f"{name}: {message}", file=sys.stderr)
        if len(messages) > SHOWN_PER_FILE:
            print(
                f"{name}: ... and {len(messages) - SHOWN_PER_FILE} more (fix these first; "
                f"the rest usually follow)",
                file=sys.stderr,
            )
    if total:
        print(f"spec-tasks-check: {total} finding(s) in {len(findings)} file(s)", file=sys.stderr)


_tests_at: dict[str, set[str]] = {}


def tests_at(sha: str) -> set[str]:
    """Every `func TestX(` the commit defines, so a cited test can be resolved to it."""
    if sha not in _tests_at:
        result = subprocess.run(
            ["git", "grep", "-h", "-I", "-o", "-E", r"func (Test[A-Za-z0-9_]+)\(", sha, "--", "."],
            cwd=root,
            capture_output=True,
            text=True,
        )
        names = set()
        for line in result.stdout.splitlines():
            match = re.match(r"func (Test[A-Za-z0-9_]+)\(", line.strip())
            if match:
                names.add(match.group(1))
        _tests_at[sha] = names
    return _tests_at[sha]


def coverage_pairs(text: str) -> list[tuple[str, str]]:
    """The `TestX` (`E-xx`) pairs a multi-row coverage row declares."""
    return COVERAGE_PAIR.findall(text)


def cited_test_names(text: str) -> set[str]:
    """The test names a passage claims, with wildcard families removed."""
    names = set(TEST_NAME.findall(TEST_WILDCARD.sub("", text)))
    return {name for name in names if not name.endswith("_")}


def is_ancestor(sha: str) -> bool:
    """Whether HEAD contains the commit, so evidence cannot point at a branch."""
    result = subprocess.run(
        ["git", "merge-base", "--is-ancestor", sha, "HEAD"],
        cwd=root,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    return result.returncode == 0


def check_cited_tests(
    path: Path, where: str, text: str, commits: list[str], planned: set[str]
) -> None:
    """A cited test must exist at the commit the passage names, and still at HEAD.

    The SHA check above only proves the commit is real; a task can cite a commit that
    predates the tests it claims, or a name that no commit ever defined. A name a
    later, unchecked task owns is skipped: the plan may name the test before it exists.
    HEAD is checked as well, because a name that resolves at its own evidence commit
    proves nothing once a later commit renames or deletes it: the evidence row would
    keep citing a test the branch no longer has.
    """
    names = sorted(cited_test_names(text) - planned)
    if not names:
        return
    # The same commit arrives from an evidence row, an inline mention, and the
    # row's PR line; print each one once.
    commits = sorted(set(commits))
    known: set[str] = set()
    for sha in commits:
        known |= tests_at(sha)
    live = tests_at("HEAD")
    for name in names:
        if commits and name not in known:
            fail(
                path,
                f"{where} cites {name}, which no test defines at "
                f"{', '.join(commits)}",
            )
        elif name not in live:
            fail(
                path,
                f"{where} cites {name}, which no test defines at HEAD "
                f"(renamed or deleted after its evidence)",
            )


def artifact_pins(path: Path) -> dict[str, str]:
    """The revision a sibling artifact pins for itself in its own header."""
    text = path.read_text()
    pins = {}
    for match in re.finditer(
        r"^- \*\*(Requirements|Contract|Design) revision\*\*:\s*(\d+)", text, re.MULTILINE
    ):
        pins[match.group(1)] = match.group(2)
    return pins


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

    planned: set[str] = set()
    for task in tasks:
        if not task["checked"]:
            planned |= cited_test_names("\n".join(task["lines"]))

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
                elif not is_ancestor(sha):
                    fail(
                        path,
                        f"{task['id']} cites {sha}, which HEAD does not contain",
                    )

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
            elif not is_ancestor(sha):
                fail(
                    path,
                    f"{evidence_id} cites {sha}, which HEAD does not contain: evidence "
                    f"must be on this branch, not on another",
                )
        check_cited_tests(path, f"{evidence_id}", line, commits, planned)

    row_commits = {}
    for evidence_id, line in defined.items():
        columns = [column.strip() for column in line.strip().strip("|").split("|")]
        if len(columns) >= 4:
            row_commits[evidence_id] = BACKTICKED_COMMIT.findall(columns[2])

    # A coverage row with no evidence record is a plan, so the test it names may not
    # exist yet; the same goes for a test an unchecked task names.
    for line in lines:
        if COVERAGE_ROW.match(line) and not EVIDENCE_REF.search(line):
            planned |= cited_test_names(line)

    # A completed task's own prose cites tests too: resolve them against the evidence
    # it points at, so a name no commit ever defined cannot survive in the note. That
    # check reads the cited commit only; `check_cited_tests` also reads HEAD, which is
    # what catches a rename made after the evidence was recorded.
    for task in tasks:
        if not task["checked"]:
            continue
        block = "\n".join(task["lines"])
        commits: list[str] = []
        for reference in set(EVIDENCE_REF.findall(block)):
            commits.extend(row_commits.get(reference, []))
        # A block may cite a commit inline ("landed in `abc1234`"); a name it claims
        # has to resolve against one of them.
        for sha in BACKTICKED_COMMIT.findall(block):
            if commit_exists(sha):
                commits.append(sha)
        check_cited_tests(path, task["id"], block, commits, planned)

    # The Coverage table's Verification column names the tests that prove an AC. Its
    # Evidence record column names the rows that contain them.
    #
    # A row that cites more than one round must say which round proves which test:
    # unioning every cited row's commits lets one correct row launder a test another
    # round added, so `AC-ORDER-014` pointed at `E-09` for tests `E-11` and `E-12`
    # define. Pair them as `TestX` (`E-xx`) and each pair resolves against that row.
    for line in lines:
        if not COVERAGE_ROW.match(line):
            continue
        columns = [column.strip() for column in line.strip().strip("|").split("|")]
        if len(columns) < 6:
            fail(path, f"coverage row is malformed (want AC | op | task | issue | tests | evidence): {line}")
            continue
        tests_cell, evidence_cell = columns[4], columns[5]
        cited = sorted(set(EVIDENCE_REF.findall(evidence_cell)))
        criterion = line.split("`")[1]
        if len(cited) > 1:
            paired = coverage_pairs(tests_cell)
            paired_names = {name for name, _ in paired}
            for name in sorted(cited_test_names(tests_cell) - planned):
                if name not in paired_names:
                    fail(
                        path,
                        f"coverage row {criterion} cites {name} without the evidence row "
                        f"that proves it; pair it as `{name}` (`E-xx`) since the row cites "
                        f"{', '.join(cited)}",
                    )
            for name, reference in paired:
                commits = row_commits.get(reference)
                if commits is None:
                    fail(
                        path,
                        f"coverage row {criterion} pairs {name} with {reference}, "
                        f"which has no evidence row",
                    )
                    continue
                check_cited_tests(
                    path, f"coverage row {criterion} ({name} -> {reference})",
                    f"`{name}`", commits, planned,
                )
            continue
        commits = []
        for reference in cited:
            commits.extend(row_commits.get(reference, []))
        if commits:
            check_cited_tests(path, f"coverage row {criterion}", line, commits, planned)

    # tasks.md pins the revisions it was drafted from; the artifacts pin their own.
    pins = dict(TASKS_PIN.findall(text))
    siblings = {
        "Requirements": path.parent / "requirements.md",
        "Contract": path.parent / "api-contract.md",
        "Design": path.parent / "design.md",
    }
    for name, pinned in pins.items():
        sibling = siblings[name]
        if not sibling.exists():
            continue
        theirs = artifact_pins(sibling).get(name)
        if theirs is not None and theirs != pinned:
            fail(
                path,
                f"pins {name} revision {pinned} but {sibling.name} is at {theirs}; "
                f"re-draft the tasks against the approved revision",
            )

report()
if findings:
    sys.exit(1)
print(
    f"spec-tasks-check: {checked_tasks} task(s) and {checked_evidence} evidence row(s) "
    f"across {checked_specs} spec(s)"
)
sys.exit(0)
PY
