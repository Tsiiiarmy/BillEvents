# BillEvents: developer handoff

31 December 2026. Read `STATUS.md` first for what works and what is missing.

## The four apps

| Folder | What | Address |
|---|---|---|
| `backend` | Go API (Gin, pgx, sqlc, goose), PostgreSQL 17 | localhost:8080 |
| `frontend` | Customer site and door page (React, Vite, Tailwind 4) | localhost:5173 |
| `organizer` | Organizer portal | localhost:5174 |
| `backoffice` | Staff back office | localhost:5175 |

Use `localhost` everywhere, never `127.0.0.1` in the browser: the session cookie belongs to `localhost`.

## Commands (from `backend`, in PowerShell)

```powershell
docker compose up -d                 # database
go run ./cmd/migrate up              # apply migrations
go run ./cmd/seed                    # sample events
go run ./cmd/api                     # start the API
go run ./cmd/staff grant <email> <role>
go run ./cmd/staff list

go vet ./...
go test -p 1 ./... -count=1          # -p 1 is required: tests share one database

# After changing any queries.sql
docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.29.0 generate

# Every migration must also run on the test database
$env:DATABASE_URL = (Select-String '^TEST_DATABASE_URL=' .env).Line.Split('=',2)[1]
go run ./cmd/migrate up
Remove-Item Env:DATABASE_URL

# Virus scanner (heavy: start it only when needed)
docker compose -f compose.clamav.yaml up -d
docker compose -f compose.clamav.yaml stop

# Port 8080 is busy
Stop-Process -Id (Get-NetTCPConnection -LocalPort 8080 -State Listen).OwningProcess -Force
```

## Where things live in `backend`

| Path | What |
|---|---|
| `cmd/api` | Startup. `main.go` wires everything, `fayda.go` and `scanner.go` read those settings |
| `internal/httpapi` | Routes (`router.go`), handlers, roles. `deps.go` lists what the router needs |
| `internal/accounts` | Accounts, sessions, staff roles |
| `internal/applications` | Organizer applications and documents |
| `internal/events` | Events, review, organizer tools |
| `internal/orders` | Orders, stock, tickets, QR signing, door |
| `internal/fayda` | National ID sign-in |
| `internal/scan` | ClamAV client |
| `internal/storage` | Files on disk |
| `migrations` | Database changes. Latest: 00017 |

## Rules to keep

- Money is in santim (whole numbers). Times are stored in UTC and shown in Ethiopian time (UTC+3).
- The server calculates every price and decides every permission. The screens only hide what would be refused.
- Audit tables are append-only: the database itself refuses edits.
- Never edit a migration that has already run. Add a new one.
- Pages never call `fetch` directly. They use `src/api`.
- Never commit `.env`, `cookies.txt`, `requests/signin.json` or `backend/data`.

## Fayda

1. The portal opens `/organizer/identity/start`, which redirects to Fayda.
2. Fayda returns to `/callback` with a one-time code.
3. The server exchanges it, checks both signed answers, and saves name, birth date, phone and Fayda's private reference in `identity_verifications`.
4. Applications copy the identity from there. A browser that sends one gets a 400.

Good to know:
- The sandbox client is "Test 6 (Port 3001)" from partner.fayda.et/docs, so in development the API also listens on port 3001.
- Test FAN `3078213602903794`, code `111111`. Real FANs do not work in the sandbox.
- The sandbox's settings page and its tokens name different issuers. `client.go` accepts exactly those two.
- Its ID token is not signed with RS256, although the guide says so. `client.go` accepts RS256, PS256, ES256 and EdDSA.
- Verifications in progress are kept in memory, so a restart cancels them.
- Fayda does not share the ID number. `id_last4` stays empty for new applications.
- An application keeps the identity it was first submitted with, even after a resubmission.

## Uploads

`httpapi.ScanUploads` wraps the storage, so nothing is saved without a scan. Without `CLAMAV_ADDR`, scanning is off in development, and the server refuses to start in production. Files uploaded before 31 December 2026 were never scanned.

## Before running more than one server

These live in one server's memory or disk and must move first: Fayda verifications in progress, rate limits, and uploaded files.

## Before putting it behind a proxy

- `SetTrustedProxies(nil)` in `router.go` must name the proxy. Otherwise every visitor seems to share one IP address and shares its rate limit.
- The API and the three sites must share one parent domain, or the session cookie will not be sent.

## Problems already solved

| Symptom | Cause |
|---|---|
| A route answers 404 `not found` | Its store is missing in `Deps` or `main.go`. Compare the route list printed at startup |
| `relation does not exist` | The migration did not run on that database |
| `undefined` names after a query change | `sqlc generate` failed or was not run |
| Code changes have no effect | Go does not reload. Restart the server |
| Works on Windows, fails on Linux | A file name differs in capital letters, or was never committed |
| Uploads refused with "can't check files" | `CLAMAV_ADDR` is set but ClamAV is not running |

## Next

1. Payments, email and SMS, hosting: waiting for BillPay (see `STATUS.md`).
2. Possible without waiting: translations (am, om, ti), loading portal pages one at a time, deployment files, an authenticator app for staff.