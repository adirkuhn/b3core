# b3core

Multi-tenant platform for analysing B3 (Brazilian Stock Exchange) equities and options, with public data ingestion, quantitative option pricing, strategy suggestions and a trading journal.

**Status:** Phase 1 in progress. There is nothing to run yet.

- [Requirements and roadmap](requirements.md)
- [Phase 1 design](docs/design/phase-1.md)
- [Development rules](CLAUDE.md)

## Development

Requires Go (version in `go.mod`), a C compiler for the race detector, and a running Docker daemon for the integration tests.

```sh
make check   # formatting, module tidiness, vet and tests, same as CI
```

This project is for analysis and education. It is not investment advice.
