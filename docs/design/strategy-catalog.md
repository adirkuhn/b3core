# Strategy catalog

A page lists every strategy of the engine. A platform admin turns each one on
or off, tunes its parameters and builds new strategies from leg templates.
The configuration is global: one for the whole platform, owned by the system
tenant like the settings.

Status: built: catalog, on/off, parameters, custom strategies with preview,
and on each strategy its ideas in the latest session and how its past
scenarios ended.

As built, the record of a strategy comes from the scenarios of the Ideas
page: its ideas in the latest session with ideas, and its scenarios settled
with a known profit, with those that earned. It reads the whole table once a
page, so it is on the admin catalog only.

The ideas of the Ideas page and the past scenarios follow the configuration
too, from their next run: a strategy turned off has no new scenario, and a
tuned one is built with its values. Scenarios made before keep the values of
their day.

## 1. Catalog

Every built-in structure gets a descriptor in the domain
(`domain/strategy/catalog.go`):

- `Structure`, family (directional, volatility, income, rate, line);
- when the engine suggests it: regimes, IV brackets, setups, results;
- risk: limited or unlimited loss, debit or credit;
- its parameters, each with key, kind (delta, share, sessions, count, ratio),
  default, minimum and maximum.

The defaults are today's constants, so nothing changes until an admin tunes a
strategy. A test checks that every structure of `structuresFor` has a
descriptor, and that every default is within its limits.

### Parameters

Each constant that belongs to one strategy becomes a parameter of it. The
ones shared by every strategy stay in the settings (fees, IV brackets,
margin shock).

| Strategy | Parameters (default) |
|---|---|
| Short strangle | sold delta (0.20) |
| Long strangle | bought delta (0.25), sessions before the results (5), use the typical move (on), straddle over (1.3), priced over (0.8) |
| Short / long straddle | sessions before the results (5) |
| Far puts | lowest and highest delta (0.03, 0.12) |
| Premium put / call | nearest, typical, farthest days (21, 31, 42), delta (0.16), protection delta (0.05), exit days (21), buy back (0.35) |
| Debit spreads | least delta (0.15), take profit (2x), partial at (1.5x), exit sessions (5) |
| Credit spreads, condor | delta range (0.15 to 0.45; 0.10 to 0.30), least wing delta (0.05) |
| Call / put backspread | sold delta (0.55), bought delta (0.27), exit sessions (10) |
| PMCC | long delta (0.80) |
| Fence | bought (0.40), sold put (0.15), call (0.25) |
| THL family | long sessions (80, 105, 130), strangle delta (0.30) |
| Calendars | later sessions (10, 21, 130) |
| Box | least share (1.02) |
| Every strategy | on or off; expiry window (10, 21, 45 sessions; 60 for debits) |

The full list is generated from the descriptors and published in the page.

### Engine

`Rules` gains `Strategies map[Structure]Config`, where `Config` holds
`Enabled` and the values of the parameters. `structuresFor` leaves out a
strategy that is off. Each builder reads its values from the config instead
of the constant. The backtest uses the config of when it runs, the same as
the ideas.

## 2. Custom strategies

An admin builds a strategy from up to four legs. Each leg says:

- side: buy or sell; instrument: call, put or the share; ratio: 1 to 10;
- strike: by delta (0.01 to 0.99), by distance from the spot (-50% to +50%),
  at the money, or a distance from another leg;
- expiry: the expiry window of the strategy, or later than another leg by a
  window of sessions (calendars and diagonals).

The strategy also says:

- when to suggest it: regimes, IV brackets, optional setup direction,
  optional results window;
- exits: take profit as a share of the most it can earn, stop as a share of
  the most it can lose or at the break-evens, sessions before the expiry to
  exit;
- name and description, shown on the ideas.

The engine builds a custom strategy with the same menu as the built-in ones:
legs at the book, the same returns, fees, odds, margin, plan and backtest. A
custom strategy that cannot be built on an asset (no strike near a delta, no
later expiry) gives no idea there.

Limits: 50 custom strategies. Names are 3 to 60 characters, descriptions up
to 500, plain text only.

A strategy whose loss is unlimited is allowed, and its ideas say so, as the
short strangle does today: like the calls sold alone, it is suggested only if
it earns something, with the margin of the rules in its plan.

As built:

- the stop is a share of the most it loses; a stop at the break-evens is not
  offered, since the levels of every idea already carry a stop by the chart;
- a later leg takes its option from a later window of the whole template
  (`later_expiry`), not one per leg;
- names and descriptions refuse control characters and invisible formatting
  ones, such as a right-to-left override.

## 3. API

All requests and responses validated by OpenAPI 3.1 contract tests. Admin
routes need a session of a platform admin and the CSRF token, like the
settings.

| Method | Path | Body / result |
|---|---|---|
| GET | `/api/v1/admin/strategies` | Every strategy, built-in and custom: descriptor, config, ideas in the last session, backtest win rate |
| GET | `/api/v1/admin/strategies/{id}` | One strategy |
| PUT | `/api/v1/admin/strategies/{id}/config` | `{enabled, parameters: {key: number}}`; each value checked against its limits; 422 with the field otherwise |
| DELETE | `/api/v1/admin/strategies/{id}/config` | Back to the defaults |
| POST | `/api/v1/admin/strategies` | A custom strategy (template above); 201 with its id |
| PUT | `/api/v1/admin/strategies/{id}` | Changes a custom strategy; 409 on a built-in one |
| DELETE | `/api/v1/admin/strategies/{id}` | Deletes a custom strategy; its saved ideas stay in the journal |
| POST | `/api/v1/admin/strategies/preview` | `{template, ticker}`: the legs, payoff curve and returns on the last session, without saving |

As built, `{id}` is the name of a built-in structure (`short_strangle`) or the
key of a custom one (`custom_abcdefgh`, eight random letters chosen by the
server, never changed). The key fits every column that holds a structure, so
ideas, scenarios, watchlist entries and backtests carry it unchanged; the
`structure` schemas accept it. Its name comes from `GET
/api/v1/strategies/custom`, readable by any user. Validation errors answer 400
`VALIDATION_FAILED` with the field, as the rest of the API does; a built-in
strategy answers 409 `BUILT_IN_STRATEGY` to a change or a delete, and the 51st
custom one 409 `TOO_MANY_CUSTOM_STRATEGIES`.

The preview needs the market, which the admin process does not read, so it is
`POST /api/v1/strategies/preview` on the API process: a session of a platform
admin only, never an API key, 20 a minute. It builds the template alone and
answers the best idea, or why there is none.

## 4. Storage

Migration `strategy_catalog`, by goose:

- `strategy_configs (structure text PK, tenant_id = system, enabled bool,
  parameters jsonb, updated_at)`;
- `custom_strategies (id uuid PK, tenant_id = system, name, description,
  template jsonb, created_at, updated_at)`.

Both force RLS with the policy of `system_configs`: the app role reads, the
admin role writes. An isolation test checks that another tenant reads
nothing. The template is checked in the domain before it is saved and again
when read.

## 5. Events

Through the outbox, in the transaction of the change:

- `strategy.config.changed` (`urn:b3lab:strategy:<id>`): structure, enabled,
  changed parameter keys;
- `strategy.config.reset`;
- `strategy.custom.created`, `strategy.custom.changed`, `strategy.custom.deleted`
  (`urn:b3lab:strategy:custom:<uuid>`): id, key, enabled and the number of
  legs; the name stays out of the events.

`docs/events.md` is regenerated.

## 6. Page

Admin, Estratégias:

- list grouped by family, with search, on/off switch, risk, when it is
  suggested, ideas in the last session and backtest win rate; custom ones
  marked;
- detail: explanation, parameters with default, limits and a reset per
  field, and a preview of the payoff on a chosen ticker;
- new strategy: leg editor (up to four), conditions, exits, live preview.

Changes apply from the next run of the ideas, and the page says so.

## Acceptance

1. Every built-in strategy is listed, with its parameters at today's values.
2. A strategy turned off gives no new idea; turned on again, it does.
3. A tuned parameter changes the strikes the engine picks, checked by a
   domain test per parameter kind and by the short strangle delta end to end.
4. A value out of its limits is refused with 422 and the field.
5. Reset brings back the defaults.
6. A custom strategy (a 1x2 put ratio by delta, for example) gives ideas with
   returns, fees, odds, plan and backtest, like a built-in one.
7. A custom strategy that does not fit an asset gives no idea and no error.
8. Only a platform admin can read or change the catalog; a user gets 403.
9. Every change records its event in the same transaction.
10. Ideas already saved in the journal keep their legs when a strategy is
    changed or deleted.

## Build order

1. Catalog and on/off.
2. Parameters of the built-in strategies.
3. Custom strategies and preview.
4. Page for each step as it lands.
