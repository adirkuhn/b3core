# b3core

Multi-tenant platform for analysing B3 (Brazilian exchange) equities and options: data ingestion, option pricing, strategy suggestions, trade journal, public API and admin observability console.

`requirements.md` is the full specification. Read the relevant section before designing a feature. Detailed rules live in `.claude/rules/` and load when matching files are touched.

**Status:** Phases 1 to 5 are built. Compact option storage and the history setting are built (`docs/design/phase-6.md`, "Storage and history"). Phase 6 has imported PE and PR. The redesign is built (`docs/design/terminal-redesign.md`). The first batch of strategy rules is built (`docs/design/strategy-rules.md`). The trade legs, the backtest of a past session and the portfolio consolidator are built (`docs/design/portfolio.md`). The stock screener is built (`docs/design/screener.md`). The daily scan of early RSI breakouts, the Sinais page and per-user alerts, in the site and on Telegram, are built (`docs/design/signals.md`). The watchlist, with the user's prices, the setups, new ideas and entry prices of strategies, checked after each session, is built (`docs/design/watchlist.md`). The ideas of the course chat, the false breakout setup, the plan of a trade and the check of the journal after each session (stop, target, manage, roll, mesh) are built (`docs/design/chat-ideas.md`). The bars of the user's own MetaTrader 5 and the intraday check of the watchlist, with the delayed quotes of B3 for the options, are built (`docs/design/realtime.md`). The strategy catalog, with each strategy turned on or off and tuned by an admin, and the strategies admins build from leg templates with a preview, is built (`docs/design/strategy-catalog.md`). The quotes of each user's own Profit Pro, read through its RTD server by `tools/profitcollector`, priced into the watchlist during the session, are built (`docs/design/profit-rtd.md`). With them, the asset page, its chain, Greeks and ideas, today's candle, the minute stats and previews of RSI breakouts are live during the session (`docs/design/profit-live.md`). The share open in the page and its chain come every 5 seconds, the weeklies in turns, and the ideas are built every minute and priced every 5 seconds (`docs/design/profit-focus.md`). The simulation of the exit of an idea, by price and day, and the reason of its entry are built (`docs/design/idea-exit.md`). The ideas of swing trades in the shares, with the odds of the same plan in the past, in a tab of their own under Ideias, are built (`docs/design/swing-ideas.md`). Next is the rest of phase 6 and the next batches of strategy ideas.

## Commands

- `make check`: formatting, module tidiness, vet and tests. CI runs the same command, so run it before every commit.
- `make vuln`: known vulnerabilities in Go and dependencies. CI runs it too.
- `go test ./internal/archtest`: layer import rules only.
- `go run ./cmd/eventcatalog`: regenerate `docs/events.md` after changing events. A test fails when it is stale.

## Workflow (mandatory)

1. **Investigate first.**
   - Bug: find the root cause, then present the bug, the solution and why it fixes the issue.
   - Feature: present the OpenAPI contracts, domain events, RLS policies and acceptance criteria.
2. **Wait for the user's input** before writing production code.
3. **TDD:** write a failing test, see it fail for the expected reason, make it pass, refactor.
4. **AppSec gate:** run the `appsec-review` skill at the end of every feature.

## Stack

- Backend: Go, Gin, GORM, Goose migrations, NATS JetStream
- Database: PostgreSQL 16+ with forced row-level security
- Frontend: SvelteKit, TypeScript, TradingView Lightweight Charts
- Integration tests: Testcontainers (PostgreSQL, NATS)

## Architecture

Dependencies point inward: `infrastructure → application → domain`.

| Layer | Contains | Must not import |
|---|---|---|
| `domain/` | Entities, value objects, events, ports | `application/`, `infrastructure/`, `internal/` |
| `application/` | Use cases (one per file), DTOs, service interfaces | `infrastructure/` |
| `infrastructure/` | Repositories, HTTP handlers, NATS, external clients | |
| `internal/` | Config, tenant, txctx, eventrecord | |

- Every state change records a domain event in the same transaction, through the outbox.
- Every HTTP endpoint has a validated request and response contract in OpenAPI 3.1.
- Every entity and event has a canonical URI (`urn:b3lab:...`) and a REST URL.
- Runtime configuration belongs in the database through the Admin Console. The only environment variables are `DB_DSN`, `GOOSE_DBSTRING`, `NATS_URL` and `MASTER_KEY`.

## Settled decisions

The user approved these. Where the specification says otherwise, follow these.

- **Sessions:** opaque server-side sessions in HttpOnly cookies. JWT validation applies only to Google ID tokens.
- **Database roles:** separate roles for app, relay and admin instead of a `bypass_rls` setting. Each process gets its own role through its own `DB_DSN`.
- **Setup wizard:** protected by a one-time token printed in the server log.
- **B3 data:** may be exposed through the public API. `api.market_data` is on by default, and an admin can turn it off.

## Public repository

Never commit secrets, real user data, `.env` files or downloaded B3 data files. Use small synthetic fixtures in tests.
