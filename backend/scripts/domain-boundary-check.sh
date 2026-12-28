#!/usr/bin/env bash
set -euo pipefail

# A domain's repository reads only its own domain's packages: when a use case needs
# another domain's data, the service declares a narrow port and adapts it to that
# domain's repository (`order`'s AccountGateway). A repository that imports another
# domain's entity reaches into its tables directly — the review round on T-010 found
# `order.repo.go` querying the users table, and T-009 found settlement reading order's.
# Services may import other domains; repositories may not.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

python3 - <<'PY'
import re
import sys
from pathlib import Path

DOMAIN_IMPORT = re.compile(r'"vibe-ddd-golang/internal/application/([a-z0-9_]+)/')

offenders = []
for repository in sorted(Path("internal/application").glob("*/repository")):
    owner = repository.parts[-2]
    for source in sorted(repository.rglob("*.go")):
        for number, line in enumerate(source.read_text().splitlines(), 1):
            match = DOMAIN_IMPORT.search(line)
            if match and match.group(1) != owner:
                offenders.append((source, number, match.group(1)))

for source, number, imported in offenders:
    owner = source.parts[-3]
    print(
        f"{source}:{number}: {owner} repository imports the {imported} domain; "
        f"declare a port in {owner}'s service and adapt it to the {imported} repository",
        file=sys.stderr,
    )

if offenders:
    sys.exit(1)

print("domain-boundary-check: repositories import no other domain.")
PY
