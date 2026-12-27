# CI

`.github/workflows/ci.yml` runs five jobs on every push and pull request, all from `backend/`. Each
one has a local twin, so a red job is usually reproducible before it reaches GitHub:

| Job | What it enforces | Local twin |
|---|---|---|
| `lint` | `golangci-lint run --new-from-merge-base=origin/main`, i.e. new code only | `make lint` (whole tree) |
| `test` | `go vet ./...`, `go test -race -cover ./...`, `make build-all` | the same three |
| `drift` | the six `scripts/*-check.sh`, with `ADR_BASE=origin/main` | `make check` (ADR base defaults to `HEAD`) |
| `migrate` | apply → `Pending: 0` → drift check → rollback → `Pending: 1` → re-apply, on a `postgres:16` service; then `go test -race ./test/...` with `TEST_POSTGRES_DSN` | needs a disposable PostgreSQL: `make migrate-apply`, `make migrate-rollback`, `make check-migrations` |
| `smoke` | build, boot against the sample config, probe `/healthz`/`/readyz` envelope and one authenticated route per domain for `401 UNAUTHORIZED` | `make build`, then boot and `curl` by hand |

The two service jobs have no local twin unless Docker or a PostgreSQL is running; that is the only
part of CI a local `make verify` cannot stand in for.

## When every job fails at once

A run whose jobs all report **failure with zero steps and `runner_name: null`** never reached a
runner: nothing in the diff caused it, and re-running produces the same instant failure. Diagnose in
this order, because the first thing that answers is the cause:

```
gh run view <run-id> --json jobs -q '.jobs[] | "\(.name) \(.conclusion) steps=\(.steps|length) runner=\(.runner_name)"'
gh repo view --json private -q .private          # GitHub-hosted minutes are metered on private repos
gh api repos/{owner}/{repo}/actions/runners -q .total_count   # 0 means no self-hosted fallback
```

- **Private repository, no self-hosted runner** → the account has run out of included Actions
  minutes or its spending limit is at zero (`Settings → Billing → Actions`). Making the repository
  public restores the free GitHub-hosted runners; that is a visibility decision for the owner.
- **A self-hosted runner exists** → CI still asks for `runs-on: ubuntu-latest`, so either register
  the runner with that label or add its label to every job.

Re-run the failed run (`gh run rerun <run-id>`) once the cause is fixed; a new push is not needed.

## Before flipping a repository public

Public history is not retractable — flipping visibility back does not unpublish what was already
cloned, forked, or indexed. Scan the whole history, not the working tree:

```
git ls-files | grep -iE '(^|/)\.env|(^|/)config\.(ya?ml|json)$|secret|credential|\.pem$|\.p12$|\.key$'
git grep -nIE '(api[_-]?key|secret|password|passwd|token|private_key|credential_key|dsn)[[:space:]]*[:=][[:space:]]*["'\'']?[A-Za-z0-9/+_.:-]{12,}'
git log --all --oneline --diff-filter=A -- '**/.env' '**/.env.*' '*.pem' '*.p12'
```

A tracked `.env` or `config.yaml`, a live key, or a real customer record is a finding to remove
**with** its history before publishing. A `*.sample` file whose values are labelled insecure
defaults, and dummy fixtures such as `+6281234567890` in a test, are not findings.
