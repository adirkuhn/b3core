---
paths:
  - "**/*.go"
---

# Go backend

- Inject dependencies through constructors, as interfaces.
- Cross-domain calls go through use cases, never directly to another domain's repository.
- Handlers stay thin: parse, validate, call the use case, map to a DTO.
- Keep GORM models in `infrastructure/`, separate from domain entities. Never return them from the API.
- Pass `context.Context` as the first argument and wrap errors with `%w`.
- Never use floating point for money. Pricing maths (Black-Scholes, Greeks, IV) may use `float64`.

## Events

- Name events `{domain}.{entity}.{past-tense-verb}`.
- Use cases call `eventrecord.Record(...)` inside the transaction. Only the relay publishes to NATS.
- Consumers live in `infrastructure/consumers/`, one struct per event type. They deduplicate by event ID in `processed_events`, ack only after persisting, and never call each other.
- Regenerate `docs/events.md` with `go run ./cmd/eventcatalog` when events change.

## Tests

- Domain and use cases: unit tests with fakes, including an assertion that the event was recorded.
- Repositories, RLS, relay and consumers: integration tests against real PostgreSQL and NATS through Testcontainers.
- Check pricing code against known reference values with an explicit tolerance.
