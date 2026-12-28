# PulseWatch

Automated endpoint monitoring platform with configurable probe intervals, latency
tracking, incident timelines, and clean public status pages for engineering teams.

## Stack

- **Backend:** Go, PostgreSQL
- **Frontend:** Next.js, Tailwind CSS (in `web/`, added in a later milestone)

## Quick start

```bash
cp .env.example .env
docker compose up -d postgres
go run ./cmd/pulsewatch
curl http://localhost:8080/healthz
```

The server applies embedded SQL migrations on startup.

## Project layout

```
cmd/pulsewatch/       application entrypoint
internal/config/      environment configuration
internal/db/          connection pool + embedded migrations
internal/httpapi/     HTTP router and handlers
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

Session tokens are signed JWTs stored in an `httpOnly`, `SameSite=Lax` cookie.
State-changing requests with a foreign `Origin` header are rejected.

## Tests

```bash
go test ./...
```

Integration tests use `TEST_DATABASE_URL` (default
`postgres://pulsewatch:pulsewatch@localhost:5433/pulsewatch_test?sslmode=disable`)
and skip automatically when the database is unreachable.

## Status

- [x] Scaffold: config, database pool, migrations, health check
- [x] Auth + monitors CRUD
- [x] Prober: scheduler, bounded worker pool, HTTP checker
- [ ] Incidents + latency/uptime rollups + snapshots
- [ ] Status pages API
- [ ] Next.js dashboard
- [ ] Public status pages (per-monitor and aggregate)
- [ ] Polish: seed data, Dockerfile, docs
