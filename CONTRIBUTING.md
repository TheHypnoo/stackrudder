# Contributing to StackRudder

You can improve StackRudder without a live AI session. A small, reproducible
bug report, a clearer example or a regression test is a good first contribution.

## Run locally

Use macOS, Linux or Windows with Git, Go 1.27.5+ and the `sqlite3` CLI. From the
repository root, try an offline example:

```sh
go run ./cmd/stackrudder --help
go run ./cmd/stackrudder replay --summary < examples/replay.json
```

The example reports two launches, one observed model and one mismatch.
It uses synthetic data. No provider login or global installation is needed.

## Make a change

1. Find the relevant package in the [code map](docs/architecture.md).
   Reproduce the problem with a small test or a documentation example.
2. Keep the change focused. Use temporary homes, fake clients and synthetic
   transcripts, not personal settings, API keys or real conversations.
3. Run the affected tests first, then the [CI checks](.github/workflows/ci.yml):

   ```sh
   gofmt -l .
   go vet ./...
   go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
   go test ./...
   ```

   Formatting and `staticcheck` should produce no output. For concurrent changes, also run
   `go test -race ./...`. Some tests start local HTTP servers. Live benchmarks
   consume quota and aren't required for a pull request.

In the pull request, describe the user-visible difference and how you
verified it. Include a migration note if existing settings or records change.

## Add a client

Interactive clients are compiled in, not loaded from a cloned project.
Register one [adapter](internal/clients/catalog.go) in
[adapters.go](cmd/stackrudder/adapters.go) and implement its session setup
next to it. See the [third-client test](cmd/stackrudder/adapter_test.go).

```go
clients.Adapter{
    Name:      "sample-agent",
    SessionID: "SAMPLE_SESSION",
    Prepare:   prepareSample,
}
```

1. **Launch.** `Prepare(clients.Session)` returns arguments, environment
   and an error. Preserve caller options. The launcher owns PATH lookup,
   recursion protection, the client marker and process replacement.
   Registration also enables help, optional links and client detection.
2. **Track work.** Translate client events into the [hook contract](internal/finish/hooks.go).
   Supply a stable session ID, checkout directory and prompt. Report
   successful foreground commands, not just commands the agent proposed.
   Work tracking and Git snapshots stay shared.
3. **Opt into capabilities.** Add `Diagnose` for client-specific checks.
   Supply all three `MCP` operations or leave it nil. A failed lookup is
   not proof a server is absent.
4. **Test in isolation.** Use a fake executable and a temporary home.
   Verify launch arguments, session identity, missing capabilities and
   removal of links. Run `go test ./internal/clients ./cmd/stackrudder`.

Registration does not create a native reviewer or cross-client worker.
For a new client, users must explicitly select an existing reviewer with
`STACKRUDDER_REVIEWER`. A new review protocol needs its own process setup
and [evidence parser](internal/finish/evidence.go).

For **research-only** integration, start with the smaller
[`Terminal` interface](internal/orchestration/trial.go). Implementing it
alone doesn't enable interactive sessions.

## Package a release

From a clean source checkout, run `sh scripts/test-install.sh` and then
`sh scripts/package.sh dist v0.3.0` with a **new** output directory. This builds
the archives and their SHA-256 manifest locally, without publishing.

Before tagging, update the release notes in `docs/releases/` and generate the
formula from the actual archives, e.g.:

```sh
sh scripts/formula.sh v0.2.0 dist > Formula/stackrudder.rb
```

The draft workflow refuses a mismatched formula or missing release notes.
Maintainers can run [Prepare draft release](.github/workflows/release.yml)
manually against an existing `v*` tag once the workflow is on the default
branch. It verifies the tag, tests the Linux package and uploads an
unpublished draft. Review the assets and test on macOS before publishing.

[MIT License](LICENSE)
