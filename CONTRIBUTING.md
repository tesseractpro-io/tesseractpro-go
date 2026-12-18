# Contributing

## Checks

```sh
make check   # gofmt, go vet, golangci-lint, tests with the race detector
```

The tests need no network or API key: they run the client against `internal/mockapi`, a mock of
the REST API and the realtime endpoint built from `spec/`. The mock fails a test when a request
or a response does not match the contract.

## The contract in `spec/`

`spec/openapi.yaml` and `spec/asyncapi.yaml` are copies of the published contract. Do not edit
them by hand; update them with:

```sh
make spec MONOREPO=/path/to/checkout
```

`scripts/sync-spec.sh` copies both files, keeps only the production entry of their `servers`
blocks, and records the versions and the source commit in `spec/VERSION`. When the contract
changes, the tests show what to do by hand:

- `TestEveryOperationHasAMethod` fails for an `operationId` without a client method.
- `TestSchemasHaveGoTypes` fails for a schema without a Go type in `types.go` or
  `realtime_events.go`.
- `TestFixturesRoundTrip` fails when a Go type no longer encodes to something its schema
  accepts. Each schema needs at least one fixture in `spec/fixtures/<Schema>.json`; add variants
  as `<Schema>.<variant>.json`.
- `TestSpecExamplesRoundTrip` fails when an example in the spec does not decode into its Go type
  and re-encode to something its schema accepts.
- `TestSpecVersion` fails until `SpecVersion` in `client.go` matches `spec/VERSION`.

## Compatibility

The library supports one major version of the API (`/v1`). Within it, responses may gain fields,
enum-like values and event types: decode them without failing, and skip unknown events.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org) (`feat:`, `fix:`, `docs:`, …);
release notes are built from them.
