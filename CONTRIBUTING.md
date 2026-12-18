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
blocks, and records the versions and the source in `spec/VERSION`. Given the published base URL
instead of a checkout (`scripts/sync-spec.sh https://api.tesseractpro.io/v1`), it downloads the
files the API serves.

The `Spec sync` workflow does the latter daily (and on manual dispatch): when the published
contract differs from `spec/`, it opens or updates a pull request from the `spec-sync` branch with
the test results in its description. Until the API serves the files, the workflow ends with a
notice.

When the contract changes, the tests show what to do by hand:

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

## CI and releases

The `CI` workflow runs on every push and pull request: gofmt, `go mod tidy`, go vet,
golangci-lint and shellcheck; then, on Go 1.23 and the latest Go release, the build, the unit
tests, the contract tests against `spec/` and the examples. It needs no secrets.

The `Release` workflow runs release-please on `main`. It keeps a release pull request with the
next version, the `CHANGELOG.md` entry and the `Version` constant in `client.go`. Merging it
tags `vX.Y.Z` and creates the GitHub release. The tag is the release: the Go module proxy serves
it to `go get`. The `publish` job, which verifies the tag and announces it to the module proxy,
runs only when the repository variable `PUBLISH_ENABLED` is `true`.

Pull requests opened by a workflow (the release pull request and the spec-sync pull request) do
not start CI by themselves: close and reopen such a pull request to run it.
