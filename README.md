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

## Status

- [x] Scaffold: config, database pool, migrations, health check
- [ ] Auth + monitors CRUD
- [ ] Prober: scheduler, bounded worker pool, HTTP checker
- [ ] Incidents + latency/uptime rollups + snapshots
- [ ] Status pages API
- [ ] Next.js dashboard
- [ ] Public status pages (per-monitor and aggregate)
- [ ] Polish: seed data, Dockerfile, docs
