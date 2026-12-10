<p align="center">
  <img src="assets/logo.svg" alt="PingLantern" width="84" />
</p>

<h1 align="center">PingLantern</h1>

Lightweight, self-hosted **uptime, IP (TCP/ICMP) & SSL certificate monitor** with a public **Status Page**, multi-channel alerting (**Discord, Telegram, Resend, HMAC Webhooks**), **Prometheus/Grafana** observability, and automated **SQLite -> S3/Cloudflare R2** snapshots — packaged as a **single Go binary** with an embedded React UI.

## Architecture

```mermaid
flowchart TD
    user["Visitors & Admin"] --> server["PingLantern Binary"]
    prom["Prometheus & Grafana"] --> server

    subgraph Core["Single Go Binary"]
        server --> db[("SQLite WAL")]
        scheduler["Probe Scheduler"] --> db
        backup["Snapshot Worker"] --> db
        scheduler --> alerts["Alert Dispatcher"]
    end

    scheduler --> targets["HTTP(S), TCP & IP Targets"]
    backup --> r2[("Cloudflare R2 / S3")]

    alerts --> discord["Discord"]
    alerts --> telegram["Telegram"]
    alerts --> resend["Resend Email"]
    alerts --> webhook["HMAC Webhook"]
```

## Key Features

- **Single binary & hardened container:** React + Vite + Tailwind UI embedded via `embed.FS`; pure-Go SQLite (`modernc.org/sqlite`, zero CGO); non-root `read_only` Docker container with `cap_drop: ALL`.
- **Deep HTTP(S) & SSL probing:** Measures DNS, TLS handshake, TTFB, and total latency; supports custom expected status codes, body keyword assertions, SSRF private-IP blocking, configurable retries before opening an incident, and gradual TLS certificate expiration alerts (30/14/7/1 days).
- **External integrations:** Out-of-the-box adapters for **Discord Webhooks**, **Telegram Bot API**, **Resend API**, and generic **HMAC-SHA256** signed webhooks — each with a one-click **Test** button in the Admin UI.
- **Public Status Page + Admin Panel:** Clean dark Status Page (`/`) with 30-bucket heartbeat bars, 24h/30d uptime percentages, SSL badges, and incident timeline; Admin Panel (`/admin`) secured with signed `HttpOnly` session cookies and Bearer API tokens.
- **Built-in Observability:** Structured JSON logs (`log/slog`), `/healthz`, `/readyz` (SQLite + scheduler watchdog), and `/metrics` (Prometheus). Optional `--profile observability` starts pre-provisioned Prometheus + Grafana with a ready-to-use dashboard.
- **Zero-downtime SQLite Backups to R2/S3:** Scheduled `VACUUM INTO` + gzip snapshots with automatic retention pruning, plus `pinglantern backup` and `pinglantern restore` CLI commands.
- **Modular Terraform (`infra/terraform/`):** Manages Cloudflare DNS + Cloudflare R2 backup bucket for an existing shared VPS by default (`enable_vps = false`), with an optional `modules/vps` cloud-init module when provisioning a dedicated VPS.

## Quick Start

### 1. Run with Docker Compose (recommended)

```bash
cp .env.example .env
# Edit PINGLANTERN_ADMIN_PASSWORD in .env
docker compose up -d --build
```

Open **http://127.0.0.1:8080** (Public Status Page) or **http://127.0.0.1:8080/admin** (Admin Panel).

To include **Prometheus** (`:9090`) and **Grafana** (`:3001`, pre-provisioned dashboard):

```bash
docker compose --profile observability up -d --build
```

### 2. Run locally from source

Requires **Go 1.23+**, **Node.js 22+**, and **pnpm**.

```bash
make build
PINGLANTERN_ADMIN_PASSWORD=dev PINGLANTERN_ALLOW_PRIVATE_IPS=true ./bin/pinglantern serve
```

### 3. CLI Commands

```bash
# Start server (default)
pinglantern serve

# Run an ad-hoc HTTP(S), TCP (IP:Port), or ICMP Ping (IP) probe
pinglantern check https://example.com
pinglantern check 1.1.1.1:443
pinglantern check 1.1.1.1

# Trigger an immediate SQLite VACUUM INTO snapshot to S3/R2
pinglantern backup

# Restore the latest SQLite snapshot from S3/R2
pinglantern restore
```

## Observability & Metrics

PingLantern exposes Prometheus metrics at `GET /metrics`:

- `pinglantern_monitor_up{monitor_id,monitor_name,group}`
- `pinglantern_check_duration_seconds{monitor_id,monitor_name,status}`
- `pinglantern_ssl_expiry_days{monitor_id,monitor_name}`
- `pinglantern_alerts_sent_total{channel_type,event_type,result}`
- `pinglantern_last_backup_timestamp_seconds`
- `pinglantern_backup_runs_total{result}`

## Infrastructure (Terraform + Existing VPS)

See [infra/terraform/main.tf](infra/terraform/main.tf) and [deploy/Caddyfile.example](deploy/Caddyfile.example):

```bash
cd infra/terraform
cp terraform.tfvars.example terraform.tfvars
terraform init
terraform plan
terraform apply
```

- By default (`enable_vps = false`), Terraform provisions only the **Cloudflare DNS** record (pointing to your existing VPS) and the **Cloudflare R2** bucket for SQLite snapshots.
- Set `enable_vps = true` to render the hardened `cloud-init` bootstrap template for a dedicated VM.

## Development & Testing

```bash
make test
```

## License

Apache-2.0
