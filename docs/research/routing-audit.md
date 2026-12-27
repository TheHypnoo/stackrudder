# Routing audit

The [trace experiment](trace-pilot.md) at 6f66cdb tested fixed process
overhead. The pilot inserted two helper profiles for StackRudder, the
router expanded them, and the harness prohibited additional delegation.
This did not test a decision to delegate. Preserve those results as a
historical control, not a head-to-head orchestration ranking.

## Reference behavior

The installed Gentle AI 5.3.0 instructions separate exploration, writing,
independent verification and native review. Its [trigger rules](https://github.com/Gentleman-Programming/gentle-ai/blob/v5.3.0/docs/trigger-rules.md)
default to direct work. Its [usage guide](https://github.com/Gentleman-Programming/gentle-ai/blob/v5.3.0/docs/usage.md)
distinguishes an assessment from an actual review. The previous run constrained
the available tools, so it cannot establish how often those triggers would
fire in an unrestricted environment.

## Decision by decision

| Design requirement | Mechanism | Limit |
| --- | --- | --- |
| Proportional work | Require an explicit exploration question before adding a specialist | Complexity, evidence and risk are supplied, not inferred. |
| Prefer deterministic checks | Offline check command and post-worker parsers | No arbitrary execution of acceptance text. |
| Reuse context | Match a bounded evidence summary to task and snapshot | Content and snapshot identity are caller assertions. |
| Model choice | Optional bounded worker and caller-ranked specialist costs | No price inference or automatic premium fallback. |
| Budget | Declared cap, then available slots, then atomic admission | A slot counts an external process, not provider-internal calls. |
| Independent verification | Required profile for high risk, separate read-only process | A verdict is not a test result. |
| Session recovery | SQLite history and immutable reservations | No daemon or automatic restart. |
| Host independence | Offline policy and provider-specific plans | The built-in live executor remains Codex-only. |

This is not a copy of Gentle AI. In particular StackRudder has no parallel
writer scheduler, automatic codebase exploration or provider-level quota
control. A forecast is not an observed tool call or a measured saving.
