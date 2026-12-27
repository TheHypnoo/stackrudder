# Workflows

## Start with the smallest sufficient action

For file syntax alone, skip the model and the ledger:

```sh
printf '[{"kind":"go_syntax","path":"internal/policy/plan.go"}]' | stackrudder check .
stackrudder route < examples/terminal/adaptive.json
```

`check` uses the same restricted parsers as post-worker verification.
It requires a nonempty check array, returns zero attempts on success and a
nonzero exit on failure. Syntax checks do not establish behavioral correctness.

## Adaptive decisions

With an `adaptive` object, profiles represent capacity, not instructions to
launch. The route and successful workflow reports include decision reasons.
Supply `complexity` and a positive `max_attempts`. These are explicit inputs;
the engine does not infer a risk level or model price from free text.

1. A worker is required. At high risk a reviewer is mandatory, even if a
   specialist would fit instead. Missing review capacity blocks execution.
2. A bounded, normal-risk task can use an explicitly configured
   `bounded_worker` model and effort. Otherwise the worker uses the request
   profile. No silent upgrades.
3. Optional `adaptive.evidence` is a caller-provided object with `task`,
   `snapshot` and a summary of at most 4096 bytes. A nonblank summary with
   matching task and snapshot is passed as untrusted data only to the worker.
   The caller must attest the snapshot. No automatic cross-session lookup.
4. Broad scope alone no longer starts a specialist. Supply a concrete
   `adaptive.exploration_question` when a separate investigation is needed.
   The worker investigates directly otherwise. Matching evidence, a bounded
   task or insufficient spare capacity still skips the specialist.
5. To choose among specialist profiles, set `adaptive.specialist_options`.
   When needed, the lowest positive integer `cost` wins (first on a tie).
   Costs are your relative estimates for that step, not inferred prices.
   A nonempty list replaces the single specialist profile. It never replaces
   the worker or reviewer. Normal-risk work does not start a
   reviewer. Verification checks are never dropped to meet a budget.

Example adaptive block (placeholder models):

```json
{
  "complexity": "broad",
  "max_attempts": 3,
  "exploration_question": "Which callers depend on retry behavior across modules?",
  "specialist_options": [
    {"model":"scout-a","effort":"medium","cost":5},
    {"model":"scout-b","effort":"low","cost":2}
  ]
}
```

In adaptive runs only, the previous step's JSON-encoded message is capped
at 4096 bytes. Oversized messages keep the start and end with an explicit
omission marker. Check primary sources rather than assuming omitted text
is evidence. The report and history include `handoff_bytes` when applicable
and `handoff_clipped: true` for shortened messages. The worker's full answer
still reaches the caller on success. This is not a token or total prompt cap.

The offline preview knows only the declared ceiling. Before live dispatch
the CLI caps it at the remaining SQLite capacity. The atomic reservation
is authoritative; losing a race fails without launching or retrying.

## Reviewer cost policy

High-risk work still requires an explicit read-only reviewer. To opt in to
price selection, list only authorized alternatives in `adaptive.reviewer_options`,
including exactly one price for the original reviewer. For example, with
`reviewer` set to model `judge`, effort `high`, add this to the adaptive object:

```json
{"reviewer_options":[
  {"model":"judge","effort":"high","cost":6},
  {"model":"economy","effort":"high","cost":2}
]}
```

Prices must be positive integers in the same relative units. Duplicate
profiles are rejected. Only a strictly cheaper profile with at least the
original effort is eligible. Ties favor the original, then list order.
The effort label does not guarantee equivalent model quality. Only include
profiles you have qualified. The route reports `lower_declared_review_cost`
when it switches. No choice changes the number of required reviews.

## Explicit workflows

Omit `adaptive` to request every named step as before.
Run `stackrudder route < examples/terminal/workflow.json` offline. The
example uses placeholder models. Use the same input for planning and
execution. The CLI recomputes the plan rather than trusting supplied steps.

Classification is deterministic, based on the declared kind and risk, not
an inference about the prose. The existing policy selects the worker
instructions, model and effort from the request. A lookup is read-only;
bug and feature tasks require an isolated writable checkout. With no helper
profiles the worker runs directly. Each optional profile explicitly names
its model and effort. No fallback or automatic upgrade is allowed.

| Input | Effect |
| --- | --- |
| `specialist` | First run a read-only investigation. Supply its evidence to the worker. |
| `reviewer` | Start a fresh read-only agent after the worker. Only a valid v5 pass verdict can approve. |
| `risk: "high"` | Require an explicit reviewer or reject the plan. Default risk is `normal`. |

Helpers receive the objective and acceptance checks. The reviewer also
receives the worker's answer. Treat all agent content as untrusted. A
review verdict is not a deterministic acceptance test or proof of quality.

### Review diagnostics

New reviews use one JSON object. The three fields below are required.
No extra keys, duplicate fields, blank evidence, prose or Markdown wrappers
are accepted. A plain PASS is valid only in the historical v4 audit.

```json
{"kind":"defect","reason":"regression","evidence":"A failed batch leaves the balance reduced."}
```

| Kind | Allowed reason |
| --- | --- |
| `pass` | `none` |
| `defect` | `test_failure`, `regression`, `scope`, `behavior` |
| `insufficient_evidence` | `tests`, `context`, `access` |

The worker owns the change. Go checks the declared local files before
review, stops on failure and tells the reviewer how many checks passed.
The reviewer inspects the checkout without rerunning tests. A syntax check
is not a suite result, and a worker's assertion is not evaluator evidence.
Required but unavailable test proof calls for insufficient evidence. The
workflow does not infer a test requirement by parsing free text, or execute
a shell command supplied there. For external test receipts see
[review audit](pilot.md#v5-review-audit).

These are reviewer reports, not independently proven facts. A rejection
returns a nonzero exit and no answer on stdout. The diagnostic and SQLite
step history include only the category and reason code, never the explanation.
A provider failure is still a failed step, not a review verdict.
The CLI never executes the free-text checks string. To require deterministic
validation before review, add a top-level field such as:

```json
"verify": [{"kind":"go_syntax","path":"parser.go"},{"kind":"json_valid","path":"testdata/sample.json"}]
```

Go parses each regular file (maximum 4 MiB) inside the workspace without
executing project code. These checks cover syntax, not behavior. The worker
record includes `checks_passed` when checked. A missing, inaccessible or
invalid file sets `check_failed` and prevents the reviewer from running.

## Shared session

Use a trusted local filesystem and a trusted SQLite CLI with JSON functions
on PATH (tested with SQLite 3.54.0). Keep the executables and session outside
the checkout. No package installation, daemon or database server is required.

```sh
stackrudder session init-db /absolute/new-private-directory 3
stackrudder session history /absolute/new-private-directory
```

These commands are offline. Use a new directory, not a single-turn
`session init` directory. No existing data is migrated. SQLite serializes
reservations with BEGIN IMMEDIATE. Every step must fit before any launch;
a duplicate ID or insufficient capacity rolls back the entire reservation.
Each process consumes a slot, not a known number of tokens. Slots are never
refunded, even for steps skipped after failure. This does not limit native
subagents, provider calls, internal retries or other directories.

## Live execution and recovery

Follow the [terminal prerequisites](terminal.md#live-execution) first.
Only after explicit approval, use `stackrudder workflow --live DIR WORKSPACE`
for a lookup or `stackrudder workflow --live-write DIR WORKSPACE` for edits,
with request JSON on stdin. The 15-minute timeout covers the whole route,
including local checks and SQLite updates. Cancellation is checked between
files and before reporting success; a file operation may finish after the
deadline. A cancelled run can leave a running entry or an already committed
step. Check history before deciding whether to retry.
Do not share a writable checkout between workflows. All steps use the same
checkout, independent Codex processes and the native environment.

On success stdout contains the worker's answer and per-step results.
On failure the CLI exits nonzero and prints no partial answer. Edits are
not rolled back. Reopen `session history DIR` after interruption. Entries
are keyed by SHA-256 of the launch ID and zero-based step number:

- `reserved`: no recorded start. Later steps may never run.
- `running`: launch authorized, completion unknown. Check the process and
  checkout before considering another run. This is not a liveness signal.
- `completed`, `failed`, `check_failed`, `missing_evidence`, `rejected`: recorded outcome.

History opens the existing database without creating one. After a crash,
SQLite may need write access to roll back an interrupted transaction before
reading. Keep the database and its journal together.

Recovery restores history and the budget, not execution. There is no
automatic retry. Use a fresh ID only with new authorization. The database
stores role, requested profile, timestamps and measurements, not raw
transcripts, answers, filenames, thread IDs or prompts. Use non-sensitive
model labels and protect stdout.

## What is observed

`stackrudder observe < events.jsonl` accepts a single recorded Codex turn.
Count distinct completed tool item IDs and distinct receiver threads on
completed spawn calls. Starts and duplicate completions do not inflate counts.
Missing evidence remains null. Worker counts describe native spawned threads,
not the number of orchestrated steps. Cached input is a subset of input and
reasoning is a subset of output. Timing is measured locally during execution.
A requested model is not an observed model. Do not mix multi-model runs
into the fixed-model benchmark or infer savings from these examples.
