# b3core

Multi-tenant platform for analysing B3 (Brazilian Stock Exchange) equities and options, with public data ingestion, quantitative option pricing, strategy suggestions and a trading journal.

**Status:** All five phases are built: accounts and the admin console, data import, option pricing, strategy suggestions, the trade journal, the web terminal, and an API for programs. See the limits below before you open it to others.

- [Requirements and roadmap](requirements.md)
- Designs: [phase 1](docs/design/phase-1.md), [phase 2](docs/design/phase-2.md), [phase 3](docs/design/phase-3.md), [phase 4](docs/design/phase-4.md), [phase 5](docs/design/phase-5.md)
- [Development rules](CLAUDE.md)
- [Deployment](deploy/README.md): a version tag deploys to a server with Docker Compose and Traefik

## Development

Requires Go (version in `go.mod`), a C compiler for the race detector, and a running Docker daemon for the integration tests.

```sh
make check        # formatting, module tidiness, vet and tests, same as CI
make web-install  # packages of the web application, needs Node 22.17 or later
make web-check    # generated client, formatting, types, tests and build
```

The web application is in `web/`. `npm run dev` serves it and forwards API requests to the two processes below. Set `DEV_API_URL` and `DEV_ADMIN_URL` when they use other ports. Run `npm run generate` after changing the contract.

### Processes

| Command | Purpose | Environment |
|---|---|---|
| `go run ./cmd/api` | HTTP API on `:8080`, or `-addr` | `DB_DSN` as `b3core_app`, `MASTER_KEY` |
| `go run ./cmd/admin` | Setup and admin API on `:8081`, or `-addr` | `DB_DSN` as `b3core_admin`, `MASTER_KEY` |
| `go run ./cmd/worker` | Handles events and stores dead letters | `DB_DSN` as `b3core_app`, `NATS_URL` |
| `go run ./cmd/ingest` | Imports rates and prices on schedule | `DB_DSN` as `b3core_ingest` |
| `go run ./cmd/relay` | Publishes the outbox to NATS | `DB_DSN` as `b3core_relay`, `NATS_URL` |

Apply migrations first, as a role with `BYPASSRLS` and `CREATEROLE`:

```sh
goose -dir infrastructure/postgres/migrations postgres "$GOOSE_DBSTRING" up
```

They create the roles without a login. Enable it outside git with `ALTER ROLE ... LOGIN PASSWORD ...`.

In production, also:

- Require TLS to PostgreSQL with `sslmode=verify-full`.
- Protect NATS with TLS and credentials, and allow only the relay and the worker to publish. The worker trusts the tenant named in an event.

Create `MASTER_KEY` with `openssl rand -base64 32` and back it up apart from the database. Without it the stored secrets are lost.

On the first start, `cmd/admin` logs a `setup_token`. Enter it on the page `/setup` to create the first tenant and the platform admin.

Serve `cmd/api` and `cmd/admin` from one HTTPS origin behind a reverse proxy, and name the proxy with `-trusted-proxies`. Otherwise all logins seem to come from one address and share its limit.

`npm run build` writes the web application to `web/build`. The proxy serves these files, answers unknown paths with `index.html`, and routes:

| Path | To |
|---|---|
| `/api/v1/admin/`, `/api/v1/setup` | `cmd/admin` |
| `/api/` | `cmd/api` |

It must also send `Content-Security-Policy: frame-ancestors 'none'` and `Strict-Transport-Security`, which a static page cannot set itself.

For the login with Google, create an OAuth client with the redirect URI `<origin>/api/v1/google/callback`, then fill in the three settings on the settings page.

### First data

Run the jobs on the page `/admin/jobs` in this order: `rates`, then `history` with the first day you want, then `scenarios`. After that they run on schedule. The analysis needs 60 sessions, and the IV Rank improves up to 252.

### API for programs

Users create keys on the page `/account/keys`. The reference is on `/docs`. Keys can read prices. A platform admin closes them by setting `api.market_data` to `off`. Who runs the platform is responsible for the rights to pass on B3 data.

### Limits

- Login and request limits count in the memory of each process. With several API processes the real limit is a multiple.
- A lost password cannot be reset in the application.
- Results in the journal leave out costs and taxes.

The API contract is in [api/openapi.yaml](api/openapi.yaml), the event catalog in [docs/events.md](docs/events.md).

This project is for analysis and education. It is not investment advice.
