# b3core

Multi-tenant platform for analysing B3 (Brazilian Stock Exchange) equities and options, with public data ingestion, quantitative option pricing, strategy suggestions and a trading journal.

**Status:** Phase 1, the technical foundation. There are no business features yet.

- [Requirements and roadmap](requirements.md)
- [Phase 1 design](docs/design/phase-1.md)
- [Development rules](CLAUDE.md)

## Development

Requires Go (version in `go.mod`), a C compiler for the race detector, and a running Docker daemon for the integration tests.

```sh
make check   # formatting, module tidiness, vet and tests, same as CI
```

### Processes

| Command | Purpose | Environment |
|---|---|---|
| `go run ./cmd/api` | HTTP API on `:8080`, or `-addr` | `DB_DSN` as `b3core_app` |
| `go run ./cmd/worker` | Handles events and stores dead letters | `DB_DSN` as `b3core_app`, `NATS_URL` |
| `go run ./cmd/relay` | Publishes the outbox to NATS | `DB_DSN` as `b3core_relay`, `NATS_URL` |

Apply migrations first, as a role with `BYPASSRLS` and `CREATEROLE`:

```sh
goose -dir infrastructure/postgres/migrations postgres "$GOOSE_DBSTRING" up
```

They create both roles without a login. Enable it outside git with `ALTER ROLE ... LOGIN PASSWORD ...`.

In production, also:

- Require TLS to PostgreSQL with `sslmode=verify-full`.
- Protect NATS with TLS and credentials, and allow only the relay and the worker to publish. The worker trusts the tenant named in an event.

The API contract is in [api/openapi.yaml](api/openapi.yaml), the event catalog in [docs/events.md](docs/events.md).

This project is for analysis and education. It is not investment advice.
