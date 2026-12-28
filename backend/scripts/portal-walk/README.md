# Portal walk

The post-deploy probe behind `E-25` in `docs/specs/wifi-2-provider-marketplace/tasks.md`: it serves
`KOPINETGO-2024/login.html` through a local RouterOS placeholder stub and walks the Storefront,
Captive Session, checkout, credential auto-login, QR render, and cookie invariance in headless
Chromium. It is not run in CI: it needs a booted API, a seeded Provider, and a Chromium binary.

The browser-free half (the client behaviour tests) runs in `make check` through
`scripts/portal-check.sh`; this directory covers the page-level claims that need a real browser.

## Prerequisites

- The API built and booted against PostgreSQL with `database.sync: false` (`./bin/vibe-ddd-golang`,
  `:8080`).
- Seeded accounts, written to `$PORTAL_WALK_OUT/accounts.json`:

  ```json
  { "provider": { "id": 1, "key": "kopi-net", "pull_token": "…", "product_id": 1 } }
  ```

  The walk logs in as admin `081299990001` / `password123` and customer `081299990003` /
  `password123`, so both Accounts and the `kopi-net` Provider (with one published Product and a
  customer Wallet balance — seed a `ledger_entries` credit until `T-005` ships the Top-Up routes)
  must exist.
- Node modules `playwright-core` and `jsqr` reachable through `NODE_PATH` (the machine usually has
  them under `~/.npm/_npx/*/node_modules`; `npm install` works when the network does).
- Chromium headless shell; defaults to
  `~/.cache/ms-playwright/chromium_headless_shell-1148/chrome-linux/headless_shell`, override with
  `PORTAL_WALK_CHROMIUM`.

## Run

```bash
node backend/scripts/portal-walk/walk_server.js &
NODE_PATH=/home/rhein/.npm/_npx/f0a362733743bae2/node_modules \
  node backend/scripts/portal-walk/walk_page.js
```

Environment: `PORTAL_WALK_OUT` (default `/tmp/portal-walk`), `PORTAL_WALK_PORT` (default `8090`),
`PORTAL_WALK_API` (default `http://localhost:8080/api/v1`), `PORTAL_WALK_CHROMIUM`.

Writes into `$PORTAL_WALK_OUT`: `shot-*.png`, `router-login.jsonl` (the CHAP-hashed submission the
stub captured), and `walk-result.json`. Exits non-zero with `WALK FAILED` on the first broken claim.
