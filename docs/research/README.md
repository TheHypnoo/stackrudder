# Research tools

These experiments are separate from [everyday sessions](../guide.md).
Run the examples from the repository root. They don't start an agent.
Live runs require explicit flags and consume quota.

- **Design a comparison:** [evaluation](evaluation.md), [terminal contract](terminal.md), [workflows](workflows.md).
- **Read the results:** [direct](direct-pilot.md), [trace](trace-pilot.md), [adaptive](adaptive-pilot.md) and [batch](batch-v3.md) pilots.
- **Understand the limits:** [routing audit](routing-audit.md) and [reviewer calibration](review-calibration.md). These historical experiments aren't a current defect rate.

Run `stackrudder help research` for command syntax. For `bench run --live`,
multiply tasks by selected arms and repeats. The default is five arms.
The budget applies per run, not to the whole experiment.

## Latest read-only comparison

[Claude Code and Codex, with and without StackRudder](review-pilot.md):
12 classifications with raw counters, timing, false positives and limits.

## Prepare the nine-run pilot offline

```sh
go run ./cmd/stackrudder pilot prepare /path/to/new-pilot synthetic low
go run ./cmd/stackrudder pilot verify /path/to/new-pilot synthetic low
```

Replace the example path with a fresh directory outside your checkout.
These commands create and check nine independent source copies, not nine
provider sessions. See the [pilot protocol](pilot.md) before live use.

## Preview a workflow offline

```sh
go run ./cmd/stackrudder route < examples/terminal/workflow.json
go run ./cmd/stackrudder observe < examples/terminal/turn.jsonl
```

The sample route reserves nothing. It shows a read-only specialist, one
worker with write access and a read-only reviewer. The observation command
extracts counters without printing messages. See [workflows](workflows.md)
for SQLite sessions, failure recovery and the explicit live execution flags.

## Terminal workflow

```sh
go run ./cmd/stackrudder plan < examples/terminal/lookup.json
go run ./cmd/stackrudder collect examples/terminal/lookup.json < examples/terminal/turn.jsonl
```

These are independent offline commands. The first prints an argument vector
and prompt, not a shell command. The second uses a synthetic recording and
produces the StackRudder trial for a comparison. The example model is a
placeholder. Neither command starts an agent or grants permissions.
See the [terminal contract](terminal.md) before using local recordings.

## Local attempt budgets

Use `stackrudder session init DIR LIMIT` with a new private directory and
`stackrudder session status DIR` to see the attempt count. Both are offline.
Read the [live execution requirements](terminal.md#live-execution)
before launching anything. A session is not a token or spending cap.

## Replay

```sh
go run ./cmd/stackrudder replay < examples/replay.json
go run ./cmd/stackrudder replay --summary < examples/replay.json
```

Use `--summary` instead of the per-launch report to get aggregate counts.
Coverage is the percentage of unique launches with an observed model
(`null` for no launches). Only launches with both models are comparable.
The example has 50% coverage and one mismatch in one comparable launch.
A mismatch alone does not establish waste or a change in quality.

## Launch attribution

Run `go run ./cmd/stackrudder replay --summary < examples/origins.json`.
Optionally set `origin` on a launch to `host`, `native_subagent` or
`automatic_review`. Use IDs unique across all origins. A response cannot
assign an origin, and repeated launches must agree on it.

The detailed report preserves supplied origins. When at least one launch has
an origin, the summary includes `by_origin` with the same metrics per group.
Unattributed launches count under `unknown`; omit the field on input rather
than guessing. Group counts partition the totals, not additional usage.

Provide one JSON array on stdin. Each event has a `kind` (`launch` or `response`), a nonblank `launch_id` and an optional `model`. Use a unique ID per launch. Events may arrive in either order. Identical repeats count once. Conflicting events of the same kind for one ID or responses without a launch fail the replay.

The JSON report lists one row per launch in launch order. Empty model strings mean missing evidence. Only a response with a model sets `observed_model` and marks a launch `resolved`, even if it differs from `requested_model`. In the example, launch `a` requested `small` but ran `large`; launch `b` remains `unresolved`.

## Compare offline trials

```sh
go run ./cmd/stackrudder compare < examples/comparison/lookup.json
go run ./cmd/stackrudder compare < examples/comparison/measured.json
```

Compare launch evidence from three supplied trials without running agents or
changing their configuration. The [comparison protocol](evaluation.md)
explains the required controls and what the results can establish.

The measured example is synthetic. StackRudder uses 250 fewer tokens than
the native baseline but introduces a regression. The report marks quality
as failed; lower token counts alone do not establish savings.
