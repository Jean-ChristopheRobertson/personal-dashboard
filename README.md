# Personal Dashboard

Local-first personal dashboard and software-learning project. The app includes a React + Vite + TypeScript frontend, Go services named `weather-service`, `nhl-service`, and `task-service`, PostgreSQL-backed habit, task, and health trackers, and an optional local observability profile (Prometheus, Loki, Grafana, and OpenTelemetry Collector).

> This is an early development scaffold, not an authenticated or production-ready application. Habit, task, and health data are persisted locally in PostgreSQL; weather is live, while some other dashboard sections may use preview data. Do not enter real personal or financial information.

## Prerequisites

- Docker Desktop with the Linux container engine running
- Git

The web frontend and Go services run in containers, so Node.js and Go are not required on the host for the default Compose workflow. For direct frontend development, install Node.js 22 or newer and use `apps/web`. To run a Go service outside Docker, install Go 1.27 or newer and run commands from its directory under `services`.

## Start the local stack

From the repository root in PowerShell:

```powershell
Copy-Item .env.example .env
# Optional: edit .env and replace the local-only passwords.
$env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://otel-collector:4318"
docker compose --profile observability up --build
```

For the app and database without observability, use `docker compose up --build` instead. Start the chosen stack with one Compose command so its services share the same configuration.

Open:

- Dashboard: http://localhost:5173
- Habit API: http://localhost:8080/api/v1/habits (requires `from` and `to` dates in `YYYY-MM-DD` format)
- Task API: http://localhost:8082/api/v1/tasks
- Task category API: http://localhost:8082/api/v1/task-categories
- Health tracker API: http://localhost:8082/api/v1/health/runs
- Weather service health: http://localhost:8080/healthz
- Weather service sample summary: http://localhost:8080/api/v1/summary
- Current Ottawa weather: http://localhost:8080/api/v1/weather
- NHL scores service: http://localhost:8081/api/v1/scores
- Task service health: http://localhost:8082/healthz

This sends the containerized Go services' structured logs to the local OpenTelemetry Collector; without the environment variable, they still write JSON logs to their container output. Then open Grafana at http://localhost:3000 (default local-only credentials: `admin` / `local-only-change-me`) and open the **Service traffic, SLOs & logs** dashboard. Prometheus is available at http://localhost:9090. It scrapes the weather, NHL, task, and Library services and retains 14 days of metrics.

The dashboard's Grafana link opens **Service traffic, SLOs & logs** using the local Grafana instance for the development or LAN stack, and the `/grafana/` route on AWS. The observability profile must be running; local Grafana is loopback-only, so the link is accessible on the host PC but not from other LAN devices.

The habit tracker lets you create, edit, prioritize, and delete habits, set a target of 1–7 completions per week, and record a daily check-in. It shows progress toward the current weekly target and a four-week completion history. The weekly activity panel summarizes daily check-ins, goals met, and per-habit progress, with navigation across up to 13 weeks. Habits and completion records are stored in PostgreSQL.

The task tracker lets you add, edit, and delete tasks, set due dates, assign editable categories, and choose low/medium/high importance. Importance colors are green, amber, and red, respectively. Tasks can repeat daily, weekly, or monthly; completing a recurring task advances its due date to the next occurrence. A series continues until its repeat setting is changed to **Never**. Deleting a category leaves its tasks intact and clears their category. Tasks and categories are stored in PostgreSQL.

The health tracker records runs (distance, duration, route, and notes), workouts with exercises and set-by-set reps/weights, and bodyweight measurements. Distance and weight units are selected per entry (km/mi and kg/lb). The Personal records panel shows each exercise's highest logged weight across both weight units and also supports manually saved records. Goals can be saved for running distance or duration, lifting weight, and bodyweight, with an optional target date and a complete/reopen action. Health data is stored in PostgreSQL.

The Library tracks books, articles, and papers, including reading status, progress, ratings, notes, categories, and tags. Search matches titles, authors, and notes; filters and sorting operate on the loaded library. Use **Find metadata** in the item form to search Open Library by title, author, or ISBN, browse editions, or look up a DOI through Crossref. Search terms are sent to the selected external provider; external cover URLs are loaded by the browser. Review the selected metadata before saving: existing values require confirmation before replacement, missing fields remain unchanged, and partial publication dates are not converted into invented dates. Lookups require internet access; provider errors or rate limits leave manual entry available. Successful provider responses are cached in memory for 15 minutes.

Use **Import Goodreads** to preview a UTF-8 Goodreads CSV export (up to 5 MB and 10,000 rows), then import the valid rows. The export is sent to your dashboard, not to an external provider. Imported books with an ISBN use an Open Library cover URL; when a cover is displayed, your browser sends that ISBN and your IP address to Open Library. Covers are not available for every ISBN. Goodreads IDs and normalized ISBNs, including equivalent ISBN-10 and ISBN-13 values, identify duplicates in the library and within the file; matches are skipped without changing existing items or adding covers to them. Duplicate checks run again at import time. Rows without either identifier cannot be reliably deduplicated. The preview and result show skipped rows and errors; recent import summaries are available in the import panel. Custom bookshelves become tags. To import a custom exclusive shelf, enter its name and choose the matching Library status before previewing. Publication years (including BCE years), half-star ratings, and available binding and ownership counts are preserved in notes. Half-star ratings are left unset because Library ratings use whole stars. Goodreads does not supply page-by-page progress. A database error rolls back the import; if the connection is interrupted, check the history before retrying.

Select **Nobel Library** within the Library to browse laureates and award motivations from the latest 15 award years in Physics, Chemistry, Physiology or Medicine, and Economic Sciences. The service fetches public data from the Nobel Prize API on demand and caches it in memory for 24 hours; it identifies older cached results if the provider is unavailable. Expand **Related publications** for a small, manually curated selection linked to Nobel background materials, DOI records, and verified free copies where available. Publications are associated with the award, not necessarily every individual laureate; many awards have not yet been curated. Following an external link contacts its provider, and free availability may change. The catalogue does not alter your reading list or its statistics. Saving papers is planned for a later phase; awards recognize contributions, not individual papers.

### Database migrations

Compose runs the `migrate` job after PostgreSQL is healthy and waits for it to succeed before starting the database-backed services. The job runs SQL files in `db/migrations` in filename order, records them in `schema_migrations`, and checks their SHA-256 checksums on subsequent starts. A PostgreSQL advisory lock prevents concurrent runners, and each migration and its ledger entry are committed in one transaction. A failure stops startup; inspect it with `docker compose logs migrate`. Rebuild the task-service image when adding migrations.

If an existing local database is missing tables from a new migration, start the database and rebuild and run the migration job with `docker compose run --build --rm migrate`. This applies pending migrations without deleting the database volume.

To update an existing local stack with Library changes, rebuild and restart it with `docker compose up -d --build`. Compose rebuilds the migration image, applies pending migrations, and rebuilds the Library service; the existing database volume is retained.

Existing databases without a migration ledger are adopted automatically: the runner replays migrations 001–004, which use `IF NOT EXISTS`, then records them. This preserves existing rows but cannot prove an existing schema matches the SQL. Before the first production deployment with this runner, back up the database and verify any manually modified schema against those files. Do not delete the database volume.

For future changes, add a new, uniquely numbered `NNN_description.sql` file; never edit or remove an applied migration. Use SQL that can run inside a transaction, without `BEGIN`/`COMMIT` or commands such as `CREATE INDEX CONCURRENTLY`. Keep schema changes backward-compatible with the previous release: application rollback does not roll back migrations. If a migration fails, correct the unapplied file and rebuild; if an applied file fails its checksum check, restore its original contents and add a new migration rather than editing the ledger.

The dashboard reports traffic, 5xx error rate, p95 latency, and two provisional rolling 7-day SLOs: at least 99% of user-facing requests return a non-5xx response, and at least 95% of successful requests complete under one second. `/healthz` and `/metrics` are excluded; 4xx responses count as non-5xx successes. These are learning targets, not production promises. Newly started storage needs to collect a full seven days before the SLO window is complete.

The Library tiles show scrape status, request rate, 5xx rate, and p95 latency. Rate tiles need recent Library traffic and at least two Prometheus scrapes; without traffic, rates may show no data. Since request counters are created on the first request with each method, route, and status, that first request may not appear in rate calculations. After changing Prometheus configuration on a running local stack, reload it with `docker compose --profile observability up -d --no-deps --force-recreate prometheus`. The AWS deployment script recreates Prometheus after updating the stack.

The **Application logs** panel has service and severity filters. In Grafana Explore, useful LogQL examples include `{service_name="weather-service"}`, `{service_name="nhl-service"} | severity_text="ERROR"`, and `{service_name="task-service"}`. The generated request ID is included in each user-facing request log and in the `X-Request-ID` response header.

If running a Go service directly on the host while the observability profile is active, point its exporter to the host-published Collector instead:

```powershell
$env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://localhost:4318"
```

In another terminal, run `go run ./cmd/weather-service` from `services\weather-service`, `go run ./cmd/nhl-service` from `services\nhl-service`, or `go run ./cmd/task-service` from `services\task-service`.

Stop containers with `Ctrl+C`, or run `docker compose down`. To also delete local database and observability volumes, run `docker compose down --volumes`; this permanently deletes that local state.

The development web port (5173) is published on all interfaces so other devices on the local network can connect. The API and database ports remain bound to `127.0.0.1`. The app has no authentication; allow inbound access only on trusted Private networks in Windows Firewall, and do not configure router port forwarding.

## Run the LAN production-like stack

The production overlay builds the frontend as static assets and serves it through Caddy, which proxies API requests to the Go services. It publishes only the web entry point on port 8088; the database and service ports remain loopback-only. Run it from the repository root using the same Compose project so it reuses the existing PostgreSQL volume and tracker data:

```powershell
$env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://otel-collector:4318"
docker compose -f compose.yaml -f compose.prod.yaml --profile observability up -d --build
```

Open `http://localhost:8088` on this PC or `http://192.168.2.17:8088` on another device on the same network. Allow inbound TCP 8088 on the Private firewall profile only. Anyone on the allowed network can currently view and modify habits because the app has no login; do not expose this port to the internet.

To switch back to the Vite development server, run `docker compose up -d --build`. Both configurations use the same PostgreSQL volume. `docker compose down` preserves it; do not use `docker compose down --volumes` unless you intend to delete the data.

## Provision a public AWS EC2 dashboard

The Terraform configuration in `infra/aws` creates a `t3.medium` EC2 instance in `ca-central-1`, a dedicated VPC and public subnet, an encrypted 40 GiB root disk, private ECR repositories, and IAM roles for Systems Manager, image pulls, and GitHub Actions. GitHub Actions uses OIDC and can publish images and run a deployment command only from `main`; ECR tags are immutable and each repository retains its 20 most recent images. The security group allows public TCP 80 and 443 only. Caddy redirects HTTP to HTTPS and requires a username and password; SSH and port 8088 remain closed. Use Systems Manager to administer the instance.

The instance installs Docker and the Systems Manager agent. Terraform does not upload the application, copy your local PostgreSQL data, or configure DNS or the dashboard password. These remain manual steps so app files and credentials are not stored in Terraform state or user data.

The default size is 2 vCPUs and 4 GiB RAM, with a 40 GiB encrypted disk. Budget roughly **US$36–45/month** for a continuously running instance in this region, before backups, data transfer, and tax. AWS credits reduce eligible charges but do not cap spending. This configuration does not create a billing alarm.

Install Terraform and the AWS CLI locally, authenticate with your AWS account, and then run from the repository root:

```powershell
Set-Location infra\aws
terraform init
terraform fmt -check
terraform validate
terraform plan -out=dashboard.tfplan
terraform apply dashboard.tfplan
terraform output
```

After applying, add these repository variables under **Settings → Secrets and variables → Actions → Variables**:

- `AWS_ECR_PUBLISH_ROLE_ARN` = `terraform output -raw github_ecr_publish_role_arn`
- `AWS_ECR_REPOSITORY_PREFIX` = `terraform output -raw ecr_repository_prefix`
- `AWS_DEPLOY_INSTANCE_ID` = `terraform output -raw instance_id`
- `AWS_DEPLOY_PATH` = the absolute path to the repository checkout on EC2

Pull requests build all production images without publishing them. Pushes to `main` publish the images to ECR using that commit's SHA as the immutable tag. After the EC2 checkout and first deployment are verified, set `ENABLE_PRODUCTION_DEPLOY` to `true` to enable automatic deployment on subsequent successful pushes to `main`. The AWS OIDC provider URL must not already exist in the account outside this Terraform state; if it does, import or reuse that provider rather than trying to create a duplicate.

Before publishing the first release with the Library service, review and apply the Terraform changes that create its ECR repository and grant image push/pull permissions. Commit the Library service and migration files with the release. Back up the production database before applying the migration.

Use the AWS Console's **Systems Manager → Fleet Manager → Managed nodes → Connect** to prepare the instance. Ensure Git, Docker Compose, curl, and AWS CLI v2 are installed. The repository is public, so the instance can fetch `main` without a GitHub token. The checkout path must be the value of `AWS_DEPLOY_PATH`. The DuckDNS hostname is `jean-christophe-robertson.duckdns.org`; point its A record to the instance public IP (`terraform output -raw instance_public_ip`) and wait for DNS to update. In the checkout's untracked `.env`, set `DASHBOARD_DOMAIN=jean-christophe-robertson.duckdns.org`, `DASHBOARD_USERNAME`, `DASHBOARD_PASSWORD_HASH`, `GRAFANA_ADMIN_USER`, a unique `GRAFANA_ADMIN_PASSWORD`, `ECR_REGISTRY`, `ECR_REPOSITORY_PREFIX`, and `IMAGE_TAG`; do not commit `.env`. Set the ECR values from the Terraform outputs. For the first ECR deployment, use the SHA of the `main` commit whose images were published. Caddy obtains and renews the HTTPS certificate automatically. Generate a password hash with `caddy hash-password` (run it from the Caddy container if Caddy is not installed on the host). Grafana will be at `https://jean-christophe-robertson.duckdns.org/grafana/`, protected by the existing Caddy login and Grafana's own login. Prometheus and Loki start with fresh production data (local history is not copied); both retain 14 days on the EC2 disk.

Deploy that first SHA manually to verify the production path before enabling automatic deployment. This starts the observability profile as well as the app and pulls its supporting images:

```bash
ECR_REGISTRY="$(aws sts get-caller-identity --query Account --output text).dkr.ecr.ca-central-1.amazonaws.com"
aws ecr get-login-password --region ca-central-1 | sudo docker login --username AWS --password-stdin "$ECR_REGISTRY"
sudo docker compose --profile observability -f compose.yaml -f compose.prod.yaml -f compose.aws.yaml pull db web weather-service nhl-service task-service library-service prometheus loki grafana otel-collector
sudo docker compose --profile observability -f compose.yaml -f compose.prod.yaml -f compose.aws.yaml up -d --no-build --pull never
```

After a successful first deploy, set `ENABLE_PRODUCTION_DEPLOY=true` in GitHub repository variables. Subsequent successful pushes to `main` deploy through SSM: the instance fast-forwards its public repository checkout to that commit, pulls the application and observability images, starts PostgreSQL, runs migrations, then restarts Compose without rebuilding, checks the existing API health endpoints and the database-backed Library statistics endpoint, validates Caddy, and records the deployed SHA in `.env`. A migration failure stops the deployment before application rollout. If later checks fail and a prior SHA is recorded, the script attempts to restore that image version without rerunning older migrations; database changes remain in place. A release from before the Library was introduced has no Library image to restore: the script restores the other services first, reports an incomplete rollback, and requires manual recovery. The first deployment has no ECR-based rollback target, so verify it manually. The browser will prompt for the configured dashboard credentials at `https://jean-christophe-robertson.duckdns.org`; `/grafana/` additionally requires the Grafana admin login. Port 80 is used only for certificate issuance and HTTPS redirection; do not expose port 8088. If the EC2 public IP changes after a stop/start, update the DuckDNS record. ECR image storage has a separate AWS charge; the lifecycle policy limits retained images. To remove the AWS resources, review `terraform plan -destroy` and run `terraform destroy`; this also deletes the EC2 root disk and all database and observability data on it, so export and verify backups first. ECR repositories must be emptied before Terraform can destroy them.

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
```

To run the API directly, first start PostgreSQL and apply migrations with `docker compose up -d db` and `docker compose run --build --rm migrate`, then set the local connection string and start the API:

```powershell
$env:DATABASE_URL = "postgres://dashboard:local-only-change-me@localhost:5432/dashboard?sslmode=disable"
go run ./cmd/weather-service
```

The API listens on http://localhost:8080 by default. The NHL service can be run in another terminal:

```powershell
Set-Location services\nhl-service
go test ./...
go run ./cmd/nhl-service
```

The NHL service listens on http://localhost:8081. The dashboard reads both services through Vite's `/api` and `/nhl-api` proxies. The NHL service returns today's games or, on an off-day, the next scheduled game day; the dashboard refreshes scores every minute.

Run the task service checks and server from another terminal:

```powershell
Set-Location services\task-service
go test ./...
go run ./cmd/task-service
```

The task service listens on http://localhost:8082; its API is available at `/api/v1/tasks` and `/api/v1/task-categories`. Recurring tasks advance through `POST /api/v1/tasks/{id}/complete`. The dashboard proxies it under `/tasks-api`.

Try `http://localhost:8080/healthz`, `http://localhost:8080/api/v1/summary`, `http://localhost:8080/api/v1/weather`, `http://localhost:8081/healthz`, `http://localhost:8081/api/v1/scores`, `http://localhost:8082/healthz`, `http://localhost:8082/api/v1/tasks`, `http://localhost:8082/api/v1/task-categories`, and `http://localhost:8082/metrics`.

The weather endpoint fetches current conditions for Ottawa, Ontario from [Open-Meteo](https://open-meteo.com/) and returns metric units. It needs no API key. The dashboard reads it through Vite's `/api` proxy and refreshes every 10 minutes. When running the frontend directly, keep `weather-service` running too so the proxy can reach `localhost:8080`.

## Current scaffold

- `apps/web` — React + Vite + TypeScript dashboard with a habit tracker and other preview sections
- `services/weather-service` — Go HTTP API with PostgreSQL-backed habit management and completion history, health, summary, current Ottawa weather, request metrics, and structured logs
- `services/nhl-service` — separate Go service for NHL schedules and scores
- `services/task-service` — PostgreSQL-backed task/category CRUD API with due dates, importance colors, and recurring series
- `services/library-service` — reading item, category, and tag APIs with optional Open Library and Crossref metadata lookup
- `services/shared/telemetry` — shared Go HTTP metrics, request logging, and optional OTLP log export
- `db/migrations` — PostgreSQL schemas for habits, dated completion records, tasks, and task categories
- `observability` — local Prometheus SLI/SLO rules, Loki, Grafana traffic/log dashboard, and OTLP collector config
- `compose.yaml` — core services plus an optional `observability` profile
- `.github/workflows/ci.yml` — frontend build/typecheck and Go test/vet checks
- `project.md` — project goals, plan, architecture, and decisions

## Next implementation slices

1. Replace remaining static preview content with accessible UI components and real data.
2. Extend the PostgreSQL-backed APIs to learning and other dashboard data.
3. Add OpenAPI contract checks and database integration tests.
4. Add alerting, dependency-health metrics, and integration freshness signals to observability.
5. Add authentication and integrations only after the security and privacy requirements are designed.
