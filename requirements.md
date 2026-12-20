
Master Project Document: B3 Quant, Options & Event-Driven Trading Journal Platform


1. Overview & Core Objectives

Build a multi-tenant platform for analyzing B3 (Brazilian Stock Exchange) equities and options, combining automated public data ingestion, technical trend/reversal chart analysis, quantitative option pricing, macro/calendar seasonality analysis, and a self-learning trading journal.
In addition to an interactive Svelte web interface, the platform exposes a contract-first REST API (Brapi & OpLab style) for external consumption and an Admin Observability Console providing full visibility into syncs, cronjobs, event routing, and dead-letter queues.

2. Core Architectural Principles


2.1. DDD + Hexagonal Architecture + SOLID

• domain/: Pure domain entities, value objects, domain events (domain/events/), action registries (actions_<domain>.go), and repository/event interfaces (Ports). Zero imports from infrastructure/, application/, or internal/.
• application/: Use cases (one file per use case), request/response DTOs, and service interfaces. Dependencies are injected via constructors using interfaces only. Cross-domain calls occur exclusively through use cases, never directly across repositories.
• infrastructure/: Concrete adapters (GORM repositories with database models separated from domain entities, thin Gin HTTP handlers, NATS JetStream publishers/consumers, B3/BCB HTTP clients, encryption, and OAuth providers).
• internal/: Shared plumbing (config, tenant, txctx, eventrecord) — imported by infrastructure/ and orchestration layers, never by domain/.

2.2. First-Class Citizens: Canonical URIs & Unique URLs

Every domain entity and event is a first-class citizen with both an immutable Canonical URI and a resolvable Unique REST/Web URL:
• Asset: URI urn:b3lab:asset:PETR4 | URL /api/v1/assets/PETR4
• Option Contract: URI urn:b3lab:option:PETRA380:2026-01-16 | URL /api/v1/options/PETRA380?expiry=2026-01-16
• Strategy Suggestion: URI urn:b3lab:suggestion:{uuid} | URL /api/v1/suggestions/{uuid}
• Trade Journal Entry: URI urn:b3lab:trade:{uuid} | URL /api/v1/trades/{uuid}
• User: URI urn:b3lab:user:{uuid} | URL /api/v1/users/{uuid}
• Domain Event: URI urn:b3lab:event:{event_id} | URL /api/v1/admin/events/{event_id}

2.3. Event-Driven Architecture (NATS JetStream + Transactional Outbox)

• Every state-changing action (including plain CRUD) raises a domain event ({domain}.{entity}.{past-tense-verb}) recorded atomically inside the same database transaction via eventrecord.Record(...) into an outbox table.
• Use cases never publish directly to NATS. A dedicated background Relay reads pending outbox records and publishes them to NATS JetStream.
• All consumers live in infrastructure/consumers/ (one struct per event type), enforce strict idempotency via a processed_events table (EventID deduplication), ack only after successful persistence, and never invoke other consumers directly.
• The complete event catalog (docs/events.md) is auto-generated via go run ./cmd/eventcatalog and enforced by an automated test that fails if stale.

2.4. Admin-Driven Dynamic Configuration (Zero Unnecessary .env)

• Environment variables are strictly minimized to DB_DSN (restricted application database role), GOOSE_DBSTRING (migration role), NATS_URL, and MASTER_KEY (for encrypting secrets at rest).
• All runtime configurations—including Google OAuth credentials, B3/BCB scraper endpoints and schedules, technical indicator thresholds, risk parameters, and feature flags—are managed through the Admin Console, stored in PostgreSQL (with sensitive values encrypted using AES-256-GCM), and audited via domain events.

2.5. Contract-First & OpenAPI 3.1

• Every HTTP endpoint has a strictly validated request/response contract (DTOs) documented and synchronized with an OpenAPI 3.1 specification.

3. Technology Stack

• Backend, Relay & Scheduler (Go / Golang):
	• HTTP Layer: Gin (thin handlers: parse → validate → call use case → map DTO) + OpenAPI 3.1 generation.
	• Persistence: GORM (isolated infra models) + Goose versioned SQL migrations (db.AutoMigrate() is strictly forbidden).
	• Messaging: NATS JetStream with Transactional Outbox, Dead Letter Queue (DLQ), and idempotent consumer tracking.
	• Quantitative & Ingestion Engine: Concurrent B3 positional parsers (COTAHIST, UP2DATA), B3 15-minute delayed intraday poller, BCB Selic/CDI client, Black-Scholes pricing, Newton-Raphson Implied Volatility solver, and technical indicator calculators.
• Frontend (Svelte / SvelteKit + TypeScript):
	• Interactive financial charting via TradingView Lightweight Charts (candlesticks, moving averages, entry, target, and stop-loss overlays).
	• Strongly-typed API client generated from the OpenAPI contract.
	• Modules: Market & Options Terminal, Trade Journal, and Admin Observability Console.
• Database (PostgreSQL 16+):
	• Strict multi-tenant isolation enforced via PostgreSQL Row-Level Security (RLS) and FORCE ROW LEVEL SECURITY.

4. Database Governance, Transactions & Multi-Tenancy

1. Versioned Migrations Only: All schema changes live in versioned Goose migration files.
2. Role Separation & FORCE ROW LEVEL SECURITY:
	• A dedicated migration (020_app_role_and_force_rls.sql) applies ALTER TABLE <table> FORCE ROW LEVEL SECURITY; to all tenant-scoped tables and configures a restricted application role (NOSUPERUSER NOBYPASSRLS) used by DB_DSN. Superuser credentials are used exclusively by GOOSE_DBSTRING during migrations.
3. Safe RLS Policy Definition:
	• Every tenant-scoped table includes tenant_id UUID NOT NULL with a policy utilizing NULLIF(current_setting('app.current_tenant', true), 'bypass_rls')::uuid to prevent invalid UUID cast errors when bypass_rls is active for super_admin.
4. Mandatory tenant.WithTenant & txctx Execution:
	• Every database read and write (including single-row operations) runs inside tenant.WithTenant(ctx, db, ...), which opens a transaction, executes SET LOCAL app.current_tenant = ?, and injects the transactional *gorm.DB into context.Context via txctx.
	• Infrastructure repositories extract the transaction via txctx.FromContext(ctx) and return an error if absent. Direct calls to db.Create or db.Save are prohibited.

5. Functional Business Scope


5.1. B3 & Central Bank (BCB) Data Ingestion

• Historical & Daily Series (COTAHIST): Automated download and parsing of daily and annual B3 files, mapping equities to their exact derivative option series (calls/puts, strikes, expirations, volume).
• Trading Session Files (UP2DATA): Ingestion of instrument metadata (American vs. European exercise style) and B3 reference implied volatility.
• Intraday Delayed Quotes (15-min delay): Periodic polling of B3's public intraday endpoint during market hours to update live prices and recalculate open-position risk.
• Risk-Free Rate (BCB): Automated retrieval of the official Selic/CDI rate from the Central Bank of Brazil API.

[
Onde estão os dados gratuitos na B3 (e o que cada um tem)


Fonte Oficial B3	Conteúdo	Frequência / Delay	Como acessar sem sofrer
COTAHIST (Séries Históricas)
	Abertura, Máxima, Mínima, Fechamento, Volume, Strikes e Vencimentos de todas as Opções e Ações.	Diário (disponível após o fechamento do pregão, ~19h).	Via biblioteca b3fileparser ou brasa em Python.
Arquivos de Pregão (UP2DATA / B3)
	Negócios consolidados, Volatilidade Implícita (IV) calculada pela B3, ajustes e cadastro de instrumentos (InstrumentsConsolidated).	Diário (após fechamento).	Via pacote brasa ou download direto do portal de arquivos da B3.
Delayed Quotes (JSON oculto)
	Cotação do dia com atraso de 15 minutos usada pelo próprio site da B3.	Intraday (atraso de 15 min).	Endpoint JSON não documentado (b3.com.br/mds/api/v1/DailyFluctuationHistory/...).

Nota importante sobre o COTAHIST: Ele não traz as gregas (Delta, Gamma, Theta, Vega) nem a Volatilidade Implícita prontas, mas traz o preço de fechamento da opção, o strike, a data de vencimento e o preço da ação-objeto. Com esses 4 dados + a taxa Selic do dia (via API do Banco Central), o Python calcula a IV e todas as gregas em milissegundos usando Black-Scholes]


5.2. Quantitative Engine, Technical Analysis & Seasonality

• Option Greeks & IV Rank: Calculation of Implied Volatility, Delta, Gamma, Theta, and Vega alongside a rolling 252-trading-day IV Rank to identify expensive vs. cheap volatility regimes.
• Chart Regime Detection: Automated classification of each underlying asset into Uptrend, Downtrend, Sideways/Range, Bullish Reversal, or Bearish Reversal using Moving Averages, RSI (IFR), ADX, ATR, Bollinger Bands, pivot breakouts, and candlestick patterns at support/resistance zones.
• Macro & Calendar Seasonality: Correlation of market dates against a structured calendar tracking week/month of the year, business days to B3 option expiration, holiday eves, festive periods (Carnival, Christmas/New Year), Brazilian/US election years, COPOM meetings, World Cup, and Olympic years.

5.3. Strategy Recommendations & Three Independent Probabilities

Cross-referencing chart regime, IV Rank, and seasonality to recommend option structures (e.g., Debit/Credit Vertical Spreads, Covered Calls, Iron Condors, Collars, Straddles) with defined entry, target, technical stop-loss (ATR/support-based), max risk/reward, and three separate probability metrics:
1. Chart Probability (prob_chart): Technical confluence score based on trend strength or reversal confirmation.
2. Theoretical Probability (prob_theoretical): Derived mathematically from option Delta and Black-Scholes log-normal distribution.
3. Historical Win Rate (prob_historical): Empirical success rate queried from PostgreSQL across past trades and historical scenarios sharing the same asset, structure, chart regime, IV Rank bracket, and seasonal context.

5.4. Trade Journal, Multi-User Auth & Public API

• Authentication: Multi-tenant user registration (Argon2id password hashing) + Google OAuth 2.0 (OIDC) using HttpOnly + Secure + SameSite session cookies, plus an initial Admin setup wizard.
• Trade Journal: Tracks which suggestions were executed vs. ignored, records actual entry/exit prices, quantities, and stop-loss triggers, and feeds outcomes back into prob_historical.
• External API (Brapi & OpLab Style): Authenticated REST endpoints (via per-user/tenant API keys) exposing quotes, technical indicators, option chains with Greeks, strategy suggestions, and journal operations.

5.5. Admin Observability & Dead Letter Queue (DLQ) Console

• Syncs & Cronjobs Monitor: Real-time execution logs, schedules, durations, processed record counts, error traces, and manual trigger controls for all B3/BCB ingestion and recalculation jobs.
• Event Topology & Routing Map: Visibility into every published event subject, canonical URI, payload, outbox state, and downstream consumer subscriptions.
• Failed Events & Dead Letter Queue (DLQ): Dedicated view for dead, stuck, or permanently failed events across the Outbox Relay and NATS JetStream DLQ streams, displaying failure reasons, retry counts, affected entity URIs, and one-click Retry or Acknowledge/Archive actions.

6. Engineering Protocol: TDD, Bug Workflow & AppSec Gate

All development work follows this mandatory lifecycle:
1. Root-Cause Analysis & Contract Design (Before Coding):
	• For Bugs: Investigate why the bug happens, design the fix, and present the root cause, solution, and expected impact before writing code.
	• For Features: Define OpenAPI request/response contracts, domain events, RLS policies, and acceptance criteria prior to implementation.
2. Test-Driven Development (TDD):
	• Write failing unit tests (domain logic, use cases, outbox enqueue assertions, event catalog freshness) and integration tests (Testcontainers with PostgreSQL for RLS/transactions and NATS JetStream for relay/consumer idempotency) before implementing production code.
3. Mandatory AppSec Review Gate (End of Every Feature):
	• Perform an AppSec audit across Go Backend, Svelte Frontend, and PostgreSQL Migrations, reporting File/Line, Severity (Critical/High/Medium), Risk, and Fixed Code for any finding covering:
		• Parameterized SQL queries (no fmt.Sprintf injection in ORDER BY, LIMIT, IN, or identifiers).
		• Explicit JWT signing method & expiration validation; zero hardcoded secrets.
		• Strict IDOR prevention (tenant_id / user_id enforced from authenticated context).
		• Request payload validation and response DTOs (no raw DB structs leaked; sensitive fields tagged json:"-").
		• SSRF, Path Traversal, and command execution protections; HTTP server timeouts and explicit CORS origins.
		• Frontend XSS prevention (sanitized HTML, safe URL protocols), HttpOnly cookie session storage (no tokens in localStorage/sessionStorage), zero private secrets in public bundle variables, and backend-enforced authorization.
		• PostgreSQL least-privilege roles with FORCE ROW LEVEL SECURITY, mandatory transactions, Argon2id/bcrypt password hashing, and zero PII/secrets in logs or error responses.

7. Implementation Roadmap

• Phase 1 — Architectural Foundation, RLS & Outbox/NATS: DDD + Hexagonal folder structure, Goose migrations (restricted app role, FORCE RLS, outbox, processed_events, domain_events), tenant.WithTenant + txctx plumbing, NATS JetStream Relay, DLQ routing, and event catalog generator/test.
• Phase 2 — Multi-Tenant Auth, Dynamic Admin & Observability Console: First-run Admin setup wizard (no .env), dynamic encrypted configuration store, email/Argon2id + Google OAuth authentication, and Admin UI for Syncs, Cronjobs, Event Topology, and DLQ management.
• Phase 3 — B3/BCB Ingestion & Quantitative Engine: Event-driven workers for COTAHIST, UP2DATA, 15-minute intraday quotes, and BCB Selic; Black-Scholes IV/Greeks solver, technical indicators, chart regime classifier, and macro/seasonal calendar.
• Phase 4 — Strategy Engine, Trade Journal & Svelte Terminal: Option strategy builder with the three separate probabilities, Svelte + TradingView Lightweight Charts UI with entry/target/stop overlays, and interactive trade journal with historical win-rate feedback.
• Phase 5 — Brapi/OpLab Public API & Hardening: Tenant/user API key management, OpenAPI 3.1 documentation portal, rate limiting, and full end-to-end TDD + AppSec audit.
With the English specification ready, how would you like to begin Phase 1?
Define the Phase 1 OpenAPI contracts & domain events (Admin setup, dynamic config, auth, and event/DLQ observability endpoints)Design the Phase 1 PostgreSQL Goose migrations (restricted app role, FORCE RLS policies, outbox, processed_events, and system_configs)
As respostas de IA podem incluir erros. Saiba mais
