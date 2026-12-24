# WiFi Store

WiFi Store service and its Mikrotik hotspot landing pages: customers create an account with a
phone number, verify it with an SMS one-time code, then buy and use internet vouchers.

```text
wifi-store/
├── backend/          Go DDD service (API, auth, migrations, Swagger) — see backend/README.md
├── KOPINETGO-2024/   Static Mikrotik hotspot templates (html/css/js, no build step)
├── GLOSSARY.md       Project vocabulary (Account, OTP Challenge, Session, Principal, …)
└── .github/          CI — every job runs from backend/
```

## Backend

Go 1.26 · fx · gin · GORM/PostgreSQL · Atlas · zap · Swagger. Phone-number authentication is
first-class: two-step OTP-verified registration, password login with lockout, HS256 access tokens,
and rotating refresh sessions.

```bash
cd backend
cp config.sample.yaml config.yaml       # edit database.* for your Postgres
make run                                # HTTP :8080, gRPC :9090
```

In development the registration response includes `dev_otp` and the code is written to the log by
the `log` SMS provider, so the whole flow is testable without an SMS contract.

- API surface, envelope, configuration, and migration workflow: [`backend/README.md`](backend/README.md)
- Feature spec (requirements, contract, design, tasks):
  [`backend/docs/specs/wifi-1-phone-auth/`](backend/docs/specs/wifi-1-phone-auth/requirements.md)
- Why auth is built this way: [`backend/docs/adr/0001-phone-otp-auth-and-jwt-tokens.md`](backend/docs/adr/0001-phone-otp-auth-and-jwt-tokens.md)
- Swagger UI at `http://localhost:8080/swagger/index.html`

## Hotspot templates

`KOPINETGO-2024/` holds the Mikrotik hotspot login/voucher pages and their configuration
(`config/data/*.js`). They are static assets: no build, no tests. The template is third-party
material whose creator forbids redistribution, and `config/data/licence.js` carries a purchase
activation value — **keep this repository private**, and rotate or strip that value before sharing
the templates outside the team.

## Checks

```bash
cd backend
make quality          # format + lint + full test suite
make check            # repo map, agentic docs, spec tasks, Swagger drift
make check-migrations # committed migrations vs registered entities (needs a DB)
make swagger-gen      # regenerate API docs (CI fails on drift)
```

CI (`.github/workflows/ci.yml`) lints, tests with `-race`, builds both binaries, checks repo-map,
agentic-docs, spec task evidence, and Swagger drift, then boots the API against a Postgres service
and probes the envelope and the authenticated route surface.
