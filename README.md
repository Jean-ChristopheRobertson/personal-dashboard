# Personal Dashboard

Local-first personal dashboard and software-learning project. The current scaffold contains a React + Vite + TypeScript frontend, Go services named `weather-service` and `nhl-service`, PostgreSQL, and an optional local observability profile (Prometheus, Loki, Grafana, and OpenTelemetry Collector).

> This is an early development scaffold, not an authenticated or production-ready application. The dashboard mixes synthetic preview content with live Ottawa weather; the API does not yet persist dashboard data. Do not enter real personal or financial information.

## Prerequisites

- Docker Desktop with the Linux container engine running
- Git

The web frontend and Go services run in containers, so Node.js and Go are not required on the host for the default Compose workflow. For direct frontend development, install Node.js 22 or newer and use `apps/web`. To run the weather service outside Docker, install Go 1.27 or newer and run commands from `services/weather-service`.

## Start the local stack

From the repository root in PowerShell:

```powershell
Copy-Item .env.example .env
# Optional: edit .env and replace the local-only passwords.
docker compose up --build
```

Open:

- Dashboard: http://localhost:5173
- Weather service health: http://localhost:8080/healthz
- Weather service sample summary: http://localhost:8080/api/v1/summary
- Current Ottawa weather: http://localhost:8080/api/v1/weather
- NHL scores service: http://localhost:8081/api/v1/scores

Start the full local observability profile in a second terminal:

```powershell
$env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://otel-collector:4318"
docker compose --profile observability up --build
```

This sends the containerized Go services' structured logs to the local OpenTelemetry Collector; without the environment variable, they still write JSON logs to their container output. Then open Grafana at http://localhost:3000 (default local-only credentials: `admin` / `local-only-change-me`) and open the **Service traffic, SLOs & logs** dashboard. Prometheus is available at http://localhost:9090. It scrapes both Go services and retains seven days of metrics.

The dashboard reports traffic, 5xx error rate, p95 latency, and two provisional rolling 7-day SLOs: at least 99% of user-facing requests return a non-5xx response, and at least 95% of successful requests complete under one second. `/healthz` and `/metrics` are excluded; 4xx responses count as non-5xx successes. These are learning targets, not production promises. Newly started storage needs to collect a full seven days before the SLO window is complete.

The **Application logs** panel has service and severity filters. In Grafana Explore, useful LogQL examples include `{service_name="weather-service"}` and `{service_name="nhl-service"} | severity_text="ERROR"`. The generated request ID is included in each user-facing request log and in the `X-Request-ID` response header.

If running a Go service directly on the host while the observability profile is active, point its exporter to the host-published Collector instead:

```powershell
$env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://localhost:4318"
```

In another terminal, run `go run ./cmd/weather-service` from `services\weather-service` or `go run ./cmd/nhl-service` from `services\nhl-service`.

Stop containers with `Ctrl+C`, or run `docker compose down`. To also delete local database and observability volumes, run `docker compose down --volumes`; this permanently deletes that local state.

All exposed ports bind to `127.0.0.1`. Do not change them to public interfaces or reuse the sample passwords outside local development.

## Run frontend directly (optional)

```powershell
Set-Location apps/web
npm ci
npm run dev
```

## Run Go API checks directly (optional)

```powershell
Set-Location services\weather-service
go test ./...
go run ./cmd/weather-service
```

The weather service listens on http://localhost:8080 by default. The NHL service can be run in another terminal:

```powershell
Set-Location services\nhl-service
go test ./...
go run ./cmd/nhl-service
```

The NHL service listens on http://localhost:8081. The dashboard reads both services through Vite's `/api` and `/nhl-api` proxies. The NHL service returns today's games or, on an off-day, the next scheduled game day; the dashboard refreshes scores every minute.

Try `http://localhost:8080/healthz`, `http://localhost:8080/api/v1/summary`, `http://localhost:8080/api/v1/weather`, `http://localhost:8081/healthz`, `http://localhost:8081/api/v1/scores`, and `http://localhost:8080/metrics`.

The weather endpoint fetches current conditions for Ottawa, Ontario from [Open-Meteo](https://open-meteo.com/) and returns metric units. It needs no API key. The dashboard reads it through Vite's `/api` proxy and refreshes every 10 minutes. When running the frontend directly, keep `weather-service` running too so the proxy can reach `localhost:8080`.

## Current scaffold

- `apps/web` — React + Vite + TypeScript dashboard preview
- `services/weather-service` — Go HTTP API with health, summary, current Ottawa weather, request metrics, and structured logs
- `services/nhl-service` — separate Go service for NHL schedules and scores
- `services/shared/telemetry` — shared Go HTTP metrics, request logging, and optional OTLP log export
- `db/migrations` — initial PostgreSQL table; the API does not yet connect to it
- `observability` — local Prometheus SLI/SLO rules, Loki, Grafana traffic/log dashboard, and OTLP collector config
- `compose.yaml` — core services plus an optional `observability` profile
- `.github/workflows/ci.yml` — frontend build/typecheck and Go test/vet checks
- `project.md` — project goals, plan, architecture, and decisions

## Next implementation slices

1. Replace the static preview with accessible UI components and define its visual/data contracts.
2. Connect the Go API to PostgreSQL and add migrations, repository tests, and task/habit endpoints.
3. Add OpenAPI and contract checks; wire the UI to the API.
4. Add alerting, dependency-health metrics, and integration freshness signals to observability.
5. Add authentication and integrations only after the security and privacy requirements are designed.
