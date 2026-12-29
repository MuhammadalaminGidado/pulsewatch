# PulseWatch

Automated endpoint monitoring platform with configurable probe intervals, latency
tracking, incident timelines, and clean public status pages for engineering teams.

## Stack

- **Backend:** Go, PostgreSQL
- **Frontend:** Next.js 16 (App Router), React 19, Tailwind CSS 4, Recharts

## Quick start

Backend (terminal 1):

```bash
cp .env.example .env
docker compose up -d postgres
go run ./cmd/pulsewatch
curl http://localhost:8080/healthz
```

Dashboard (terminal 2):

```bash
cd web
cp .env.example .env.local
npm install
npm run dev
```

Open http://localhost:3000, create an account, and add your first monitor.

The server applies embedded SQL migrations on startup. The Next.js app proxies
`/api/*` to `PULSEWATCH_API_URL` (default `http://localhost:8080`), so the
browser only talks to the Next.js origin. If you change the web port, add its
origin to `ALLOWED_ORIGINS` for the API.

## Project layout

```
cmd/pulsewatch/       application entrypoint (API + prober)
internal/config/      environment configuration
internal/db/          connection pool + embedded migrations
internal/httpapi/     HTTP router and handlers
internal/prober/      checker, worker pool, scheduler
internal/incidents/   incident state machine
internal/rollups/     uptime/latency rollups
internal/snapshots/   public snapshot materialization
internal/statuspages/ aggregate status pages
web/                  Next.js dashboard
```

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/healthz` | no | Liveness + database ping |
| POST | `/api/auth/register` | no | Create account and start a session cookie |
| POST | `/api/auth/login` | no | Sign in and set the session cookie |
| POST | `/api/auth/logout` | no | Clear the session cookie |
| GET | `/api/auth/me` | yes | Current user |
| GET | `/api/monitors` | yes | List monitors owned by the current user |
| POST | `/api/monitors` | yes | Create a monitor |
| GET | `/api/monitors/{id}` | yes | Fetch one monitor |
| PATCH | `/api/monitors/{id}` | yes | Update name, URL, interval, or active flag |
| DELETE | `/api/monitors/{id}` | yes | Delete a monitor |
| GET | `/api/monitors/{id}/summary` | yes | Uptime + latency rollups for 24h/7d/30d/90d |
| GET | `/api/monitors/{id}/series?window=24h` | yes | Bucketed latency/uptime series |
| GET | `/api/monitors/{id}/checks?limit=100` | yes | Recent raw check results |
| GET | `/api/monitors/{id}/incidents` | yes | Incident timeline |
| GET/POST | `/api/status-pages` | yes | List / create aggregate status pages |
| GET/PATCH/DELETE | `/api/status-pages/{id}` | yes | Manage one status page |
| POST | `/api/status-pages/{id}/monitors` | yes | Add a monitor to a status page |
| DELETE | `/api/status-pages/{id}/monitors/{monitorId}` | yes | Remove a monitor from a status page |
| GET | `/api/public/monitors/{slug}` | no | Cached public snapshot for one monitor |
| GET | `/api/public/status/{slug}` | no | Cached public snapshot for an aggregate page |

Public snapshots are also rendered as shareable HTML pages:

| Path | Description |
|---|---|
| `/m/{slug}` | Public per-monitor page: live status, uptime strip, incident history |
| `/status/{slug}` | Public aggregate status page for a status page's monitors |

Both pages are server-rendered from the cached snapshot endpoints, send no
cookies, and revalidate every 30 seconds.

Public endpoints serve precomputed snapshots from PostgreSQL through a short
in-memory TTL cache (`PUBLIC_CACHE_TTL`, default `30s`) with `ETag` /
`If-None-Match` support and never query `check_logs` or touch the prober.

Incidents open after `FAILURE_THRESHOLD` (default 3) consecutive failed checks and
resolve after `SUCCESS_THRESHOLD` (default 2) consecutive successful checks. The
latest public snapshot per monitor is stored in `monitor_snapshots` and refreshed
in the same transaction as each check result.

Session tokens are signed JWTs stored in an `httpOnly`, `SameSite=Lax` cookie.
State-changing requests with a foreign `Origin` header are rejected.

## Tests

```bash
go test ./cmd/... ./internal/...   # make test

# Frontend
cd web && npm run typecheck && npm run lint && npm run build
```

Integration tests use `TEST_DATABASE_URL` (default
`postgres://pulsewatch:pulsewatch@localhost:5433/pulsewatch_test?sslmode=disable`)
and skip automatically when the database is unreachable.

## Status

- [x] Scaffold: config, database pool, migrations, health check
- [x] Auth + monitors CRUD
- [x] Prober: scheduler, bounded worker pool, HTTP checker
- [x] Incidents + latency/uptime rollups + snapshots
- [x] Status pages API
- [x] Next.js dashboard
- [x] Public status pages (per-monitor and aggregate)
- [ ] Polish: seed data, Dockerfile, docs
