#!/usr/bin/env python3
"""Run test mutations against the working tree and report each verdict.

A test is evidence only once it can fail (`CODING_STANDARDS.md`, "A test is evidence
only once it can fail"): remove the rule the test covers, and that test must go red.
This runs one mutation at a time, restores the file from memory, and reports `RED`,
`GREEN`, or `BUILD-FAIL` — so a mutation that does not compile is never counted as red.

A case list is a Python module that defines `CASES` and is run against `backend/`:

    from mutant_run import Case

    CASES = [
        Case(
            label="repeat answers refunded",
            file="internal/application/order/service/order.service.go",
            old="Refunded: false}, nil",
            new="Refunded: true}, nil",
            package="./internal/application/order/service/",
            tests=["TestCancel_IsIdempotent"],
        ),
    ]

    python3 scripts/mutant_run.py /tmp/cases.py

Exit status is 0 only when every case is `RED` — that is the claim the script exists
to test. `GREEN` means the mutant did not turn its test red, `BUILD-FAIL` means the
mutation did not compile, and `SKIP` means the anchor matched zero or several times,
so the case could not be applied as written.

Every anchor is checked against its file before any test runs: a `SKIP` is reported
for every offending case in one pass and the run stops there, so a stale anchor costs
one read instead of a full mutant sweep.

The file is restored from the bytes read before the mutation, not from `git`, so a
case can be run while other edits sit uncommitted in the tree. A restore that does not
match byte-for-byte aborts with the backup path printed.
"""

from __future__ import annotations

import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from pathlib import Path

RED = "RED"
GREEN = "GREEN"
BUILD_FAIL = "BUILD-FAIL"
SKIP = "SKIP"


@dataclass
class Case:
    label: str
    file: str
    old: str
    new: str
    package: str
    tests: list[str] = field(default_factory=list)


@dataclass
class Result:
    case: Case
    verdict: str
    detail: str = ""


def _test_pattern(tests: list[str]) -> str:
    if not tests:
        raise SystemExit("a case names at least one test")
    return "^(" + "|".join(tests) + ")$"


def _classify(out: str, returncode: int) -> tuple[str, str]:
    if "build failed" in out or "[build failed]" in out:
        return BUILD_FAIL, "mutation did not compile"
    failed = [line.strip() for line in out.splitlines() if line.strip().startswith("--- FAIL")]
    if returncode == 0:
        return GREEN, "mutant did not turn the test red"
    if failed:
        return RED, "; ".join(failed)
    return RED, "test binary exited non-zero"


def _anchor_skip(case: Case) -> Result | None:
    occurrences = Path(case.file).read_text().count(case.old)
    if occurrences == 1:
        return None
    return Result(
        case, SKIP,
        f"anchor matched {occurrences} times; name a longer, unique passage",
    )


def run_case(case: Case) -> Result:
    skip = _anchor_skip(case)
    if skip is not None:
        return skip
    path = Path(case.file)
    original = path.read_bytes()
    text = original.decode()

    backup = Path(tempfile.mkdtemp()) / path.name
    backup.write_bytes(original)
    try:
        path.write_text(text.replace(case.old, case.new, 1))
        proc = subprocess.run(
            ["go", "test", "-count=1", case.package, "-run", _test_pattern(case.tests)],
            capture_output=True, text=True,
        )
        verdict, detail = _classify(proc.stdout + proc.stderr, proc.returncode)
    finally:
        path.write_bytes(original)
        if path.read_bytes() != original:
            raise SystemExit(
                f"{path} was not restored; the pre-mutation copy is at {backup}",
            )
    return Result(case, verdict, detail)


def _report(results: list[Result]) -> None:
    width = max(len(result.case.label) for result in results)
    for result in results:
        tests = ", ".join(result.case.tests)
        print(f"{result.case.label:<{width}}  {result.verdict:<10}  {tests}")
        if result.verdict != RED or result.detail:
            print(f"{'':<{width}}  {result.detail}")


def run(cases: list[Case]) -> int:
    unapplicable = [skip for skip in map(_anchor_skip, cases) if skip is not None]
    if unapplicable:
        _report(unapplicable)
        print(
            f"{len(unapplicable)} of {len(cases)} anchor(s) could not be applied; "
            "no test was run",
            file=sys.stderr,
        )
        return 1

    results = [run_case(case) for case in cases]
    _report(results)
    unmet = [result for result in results if result.verdict != RED]
    if not unmet:
        print(f"all {len(results)} mutant(s) red")
        return 0
    print(f"{len(unmet)} of {len(results)} case(s) did not go red", file=sys.stderr)
    return 1


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    case_file = Path(argv[1])
    namespace: dict[str, object] = {}
    exec(compile(case_file.read_text(), str(case_file), "exec"), namespace)
    declared = namespace.get("CASES")
    if not isinstance(declared, list):
        print(f"{case_file} must define CASES = [Case(...), ...]", file=sys.stderr)
        return 2
    try:
        # The case file imports `mutant_run`, which the interpreter also loads as
        # `__main__`; rebuilding each case keeps the two copies of `Case` apart.
        cases = [
            Case(
                label=case.label, file=case.file, old=case.old, new=case.new,
                package=case.package, tests=list(case.tests),
            )
            for case in declared
        ]
    except AttributeError as err:
        print(f"{case_file}: every entry must be a Case: {err}", file=sys.stderr)
        return 2
    return run(cases)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
