# Architecture and decisions

StackRudder is intended for daily personal use and eventual open-source distribution. Go is the primary language. Start with one module and a modular monolith, not separately deployed services.

## What owns each decision?

The current terminal slice follows this dependency structure:

```text
cmd/stackrudder/          CLI wiring, JSON input and exit status
internal/
  policy/                 task intent, explicit model and effort, work instructions
  orchestration/          prepare a session and collect a trial through Terminal
  adapters/codex/         prepare invocations, execute on opt-in and parse JSONL
  budget/                 reserve local attempt slots across CLI processes
  history/                SQLite reservations and workflow step records
  replay/                 evidence, comparison controls and measurement accounting
examples/
  terminal/               synthetic request and single-turn transcript
  comparison/             equivalent trials and counterexamples
docs/                     architecture, terminal contract and evaluation protocol
```

The CLI selects the adapter. Orchestration owns the terminal interface and
imports policy and replay, never the concrete adapter. Policy reuses the
comparison controls from replay. Neither imports host or transport code.
The [workflow CLI](research/workflows.md) uses SQLite for new sessions. Its ledger
implements the orchestration interface. The daemon and additional host
integrations remain design targets.

For single-turn sessions the local filesystem owns reservations. Exclusive directory
creation claims a hashed launch ID, then a numbered slot before starting
Codex. Claims are never recycled. A crash between claims leaves the ID
unavailable but cannot launch a process. This protects a shared session
across local CLI restarts, not against tampering, disk failure or separate
sessions. No daemon or provider quota enforcement is implied.

- **Core:** resolve policies, model preferences, budgets and evidence from explicit inputs. It must not import host, agent, storage or transport implementations.
- **CLI:** provide local diagnostics, reports and configuration. Offline analysis must not require a running IDE or a paid inference call.
- **Local daemon:** design for concurrent sessions from the first running version. Give shared reservations one owner, make retries idempotent and recover state after a restart. Do not duplicate a host's scheduler or message bus.
- **Adapters:** distinguish hosts (Orca, terminal), agents (Codex, Claude Code), models and external tools. A host replacement must not require a change to policy logic. Prove this with a terminal-only scenario.

For each operation, distinguish enforcement, recommendation, observation and lack of support. A launch request is not proof of the model actually used. Do not silently upgrade to a premium model.

## Operating constraints

Use the providers' native subscription flows. The primary workflow must not need an API key, an extra inference service or access to stored credentials. Keep raw session data local and out of shared fixtures. Preserve user control over external actions.

Use a proportional, ODD-inspired workflow: understand the goal, inspect evidence, resolve material ambiguity, implement and verify. No mandatory TDD sequence. Ask the model for judgment, not for mechanical checks that software can perform. Load specialized instructions only when needed.

## Still open

See the [routing audit](research/routing-audit.md) for what the engine decides,
what the benchmark fixes and what remains unverified.

Validate daemon recovery, transport and host-specific hook coverage before promising hard limits. Orca is an integration, never a prerequisite.

Design references: [Shopify Roast](https://shopify.engineering/introducing-roast), [Stripe blueprints](https://stripe.dev/blog/minions-stripes-one-shot-end-to-end-coding-agents-part-2), [Orca orchestration](https://github.com/stablyai/orca/blob/v1.4.310/docs/site/content/docs/cli/orchestration.mdx).
