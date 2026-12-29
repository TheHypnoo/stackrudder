# How StackRudder works

StackRudder is a Go CLI. It starts the client you already use with extra
instructions and hooks. The client owns the conversation; StackRudder handles
events as short-lived processes. An ordinary session needs neither a daemon
nor the research workflow database.

## Follow one request

```text
stackrudder claude | codex | opencode
    └─ launch client with session settings and hooks
         ├─ start   → restore any active plan for this checkout
         ├─ prompt  → record the request and a Git snapshot
         ├─ stop    → compare files, check tasks and decide whether to review
         └─ review  → separate client process in a disposable copy
                         └─ result → local record or failing test for the agent
```

The session profile **asks** the agent to track multi-step work. The
program **checks** recorded results against snapshots. A reviewer can
suggest an improvement, but a suggestion alone can't reject the change.

## Code map

| Responsibility | Entry points |
| --- | --- |
| Commands and optional client links | [CLI](../cmd/stackrudder/main.go), [install](../cmd/stackrudder/install.go), [MCP clients](../cmd/stackrudder/servers.go) |
| Interactive client contract | [Catalog](../internal/clients/catalog.go) and [built-in registrations](../cmd/stackrudder/adapters.go). Launch, diagnostics and optional MCP operations are separate from research adapters. |
| Per-session settings and instructions | [Settings](../internal/settings/), [launch](../internal/launch/), [embedded profiles](../profiles/) |
| Tasks, proof commands and storage | [Work](../internal/work/work.go), [checks](../internal/work/checks.go), [store](../internal/work/store.go), [checkout preview](../internal/work/preview.go) |
| Git trees, diffs and review copies | [Snapshot](../internal/snapshot/snapshot.go). A private index keeps snapshots separate from staged changes. |
| Events and review decisions | [Hooks](../internal/finish/hooks.go), [session](../internal/finish/finish.go), [risk paths](../internal/finish/changes.go), [consent](../internal/finish/consent.go) |
| Reviewer execution and results | [Selection](../internal/finish/review.go), [process](../internal/finish/reviewer.go), [evidence](../internal/finish/evidence.go), [test summaries](../internal/finish/summary.go), [outcomes](../internal/finish/check.go) |
| Terminal interface | [Navigation](../internal/tui/tui.go), [views](../internal/tui/view.go), [settings](../internal/tui/settings.go), [installation](../internal/tui/install.go) |

## Research is a separate path

[Research commands](research/README.md) model and compare trials. The CLI
selects a terminal adapter; `orchestration` works with an interface, not
a concrete client. `policy` chooses steps from explicit inputs, and `replay`
compares requested models with observed evidence.

Single-turn launches reserve filesystem slots in `budget`. Multi-step
workflows use a SQLite ledger in `history`. These count launch attempts,
not provider spend. Neither routes an ordinary interactive request.

[Add a client](../CONTRIBUTING.md#add-a-client) · [Review behavior](checks.md)
