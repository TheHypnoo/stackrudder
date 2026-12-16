# Fixed-model pilot

The pilot compares three configurations within **one provider at a time**.
Run separate matrices for Codex and Claude Code. Never pool token counts
across providers. The original commands default to Codex.
Treat the nine cells as a feasibility check, not a significance test.

## Prepare and verify

Run `stackrudder pilot prepare DIR MODEL EFFORT` with a new private directory
outside the project. Its parent must exist. Use an explicit model and
`low`, `medium` or `high`. Use a placeholder only for rehearsals.
An existing destination is never reset. If setup fails, use a new directory.

Each task has a standalone Go queue module, tests and a SHA-256 snapshot
of the three source files in fixed order. The three configurations get
separate copies. Each cell has a `work/` source directory, a baseline
`prompt.txt` and a StackRudder-compatible `request.json` outside it.
The client order rotates across tasks in `order.txt`.

| Task | Expected before | Acceptance |
| --- | --- | --- |
| lookup | Tests pass | Identify `Ready` and its comparison with a correct source citation; no file changes. |
| bug | `TestFull` fails | Reject jobs at capacity. Only `queue.go` changes. |
| feature | Missing `Remaining` | Implement nonnegative free capacity without changing `Ready`. Only `queue.go` changes. |

Use independent Git roots for live work. Preparation does not initialize
Git or create commits. Run `stackrudder pilot verify DIR MODEL EFFORT`
before the first trial. It re-derives the starting files and rejects edits,
missing or extra files, symlinks and shared hard links between cells.
Git metadata directories inside work roots are excluded. This is a source
check, not verification of the Git configuration or agent isolation.
After a write trial the starting snapshot is expected to differ. Preserve
the results. Review changes before running any edited code in isolation.

## Live prerequisites

Keep the native and StackRudder arms free of Gentle AI configuration; enable
it only in its own arm. A new workspace alone does not isolate
[global Codex instructions](https://developers.openai.com/codex/guides/agents-md/).
Use separately prepared native subscription profiles with equivalent safety
rules. Confirm instructions, hooks, tools, permissions and login separately.
Do not copy credentials. The pilot neither provisions nor authenticates profiles.

Give the native and Gentle AI arms the same baseline prompt through Codex.
Use the direct StackRudder policy for the third arm. Match the fixed model,
effort, sandbox, task and checks. No optional helpers, extra approvals for
agent runs, retries or automatic reviews are included in the nine launches.
Stop if a configuration cannot honor the budget or equivalent safety.

## Provider-specific plans and imports

```sh
stackrudder pilot plan lookup stackrudder MODEL low --provider claude
stackrudder pilot collect lookup stackrudder MODEL low --provider claude < capture.jsonl
```

These are offline commands. Plan prints an argument vector and stdin for the
named CLI, not an isolation mechanism. It does not configure permissions or
log in. Never evaluate the output as shell text. For Claude Code, use a
separately approved, isolated session and [stream-json](https://code.claude.com/docs/en/headless).
The built-in live runner remains Codex-only. Match a concrete model ID,
not an alias. Native and Gentle AI get the same task prompt. StackRudder
uses the task policy. No extra agents are needed to prepare plans.

The Claude adapter counts successful final-result usage once, not repeated
assistant usage. Cache reads are cached input; regular input plus cache
writes are non-read input. This is a token count, not a billing formula.
Missing measurements stay unknown. Claude tool counts are distinct tool-use
requests, not confirmed completions. The final duration is provider-reported.
The adapter rejects mixed-model evidence, unsuccessful or truncated streams,
and data after the terminal result. An initialization message alone does
not prove the executed model. Compare only like-for-like captures.

## Codex import

For a successful [single-turn Codex JSONL capture](https://developers.openai.com/codex/noninteractive/):

```sh
stackrudder pilot collect lookup native MODEL EFFORT < capture.jsonl
```

Use `lookup`, `bug` or `feature` and `native`, `gentle_ai` or `stackrudder`.
Keep raw captures and answers private. The import accepts the caller's task,
client and profile labels; it cannot prove the snapshot, origin or executed
model. It emits a trial with normalized counters and no raw response text.
Use the actual trial from `run` for StackRudder if available, not both.
Record wall time, test outcomes and edits from independent evidence.
Submit one array of three matched trials per task to [compare](evaluation.md).

## Advanced matched matrices

### Offline evidence check

Run `stackrudder pilot audit lookup codex < events.jsonl` or
`stackrudder pilot audit trace claude < worker.jsonl` on a single process.
The output contains counters and flags, never the answer. A valid stream
can still have a missing answer or citations. Check the flags, not just
the exit code. For lookup and trace, the final answer must name the
relevant functions and cite their fixture paths with a starting line inside
each function (`file.go:12` or `file.go#L12`). This does not prove that the
agent read the files or interpreted them correctly. Edit tasks still need
independent tests and a change inventory.

### Prepare the advanced tasks

Run `stackrudder pilot forecast trace` before requesting a budget. Separate
`cells` (task/client/provider/mode combinations), `processes` (known planned
steps) and `ceiling` (sum of per-cell allowances). Per task, the six direct
cells can use one process each and the six adaptive cells up to three each.
Unused allowances do not transfer. These are not token limits or permission
to launch. Count native delegations and retries against the same budget.
Stop if equivalent limits cannot be enforced.

| Task | Declared scope and risk | StackRudder adaptive steps | Planned across both modes and providers | Sum of ceilings |
| --- | --- | --- | ---: | ---: |
| trace | Bounded lookup, normal | Worker | 12 | 24 |
| retry | Bounded fix, normal | Worker | 12 | 24 |
| batch | Broad change, high: rollback spans balances and IDs | Worker, reviewer | 14 | 24 |
| All | | | 38 | 72 |

These are predeclared assumptions, not predictions of model behavior.
Native and Gentle AI each start with one worker in adaptive mode. Count
their actual extra processes, rather than assuming no delegation.

Generate fresh plans after a prompt change. Do not mix earlier matrices
and new plans. Keep the same execution restrictions across arms. Explicitly
permit local read-only inspection; do not describe it as a forbidden external
tool. Record the harness instructions alongside the plan. For trace, score
both source citations and the explanation, and reject filesystem changes.

Use four new directories: one per provider (`codex` or `claude`) and mode
(`direct` or `orchestrated`). These are plans, not permission to spend.
For example:

```sh
stackrudder pilot prepare DIR MODEL low --advanced claude orchestrated
stackrudder pilot verify DIR MODEL low --advanced claude orchestrated
```

Each matrix rotates the clients across three multi-file ledger tasks:

| Task | Baseline | Independent check |
| --- | --- | --- |
| trace | Tests pass | Trace validation and retries across ledger.go and rules.go with correct line references. No edits. |
| retry | TestRetry fails | A failed debit must not consume the ID; successful retries must still deduplicate. |
| batch | ApplyBatch is absent | Test atomicity of balance and ID changes, including retries, duplicate IDs and empty batches. |

Use the same model ID and effort within a provider. Compare matching tasks
only. Mode changes prompts and coordination, not source snapshots or checks.
Each cell contains `plan.json` outside its work directory. Its steps contain
argument arrays and stdin templates, not shell commands. Apply permissions
independently: the write field describes required access, not enforcement.

Direct plans specify one worker. The `orchestrated` selector now generates
`adaptive-v5` controls. All clients see the same scope, risk and allowance.
Native and Gentle AI receive identical prompts and may choose their own
strategy. StackRudder uses the same Go decision engine as `route`; inspect
`reasons` and `max_attempts` in the plan. Do not prohibit delegation on one
arm while explicitly launching helpers on another. Log actual roles, any
internal children and checks separately. A risk assessment is not a review.
The batch fixture has no separate exploration question. The worker can
inspect the small source tree; high risk still requires review. Helpers use
the fixed benchmark model, not workflow price preferences.

These are templates. Use `stackrudder pilot handoff < previous-answer.txt`
on the preceding answer, not the raw transcript. Pass the JSON-encoded
`evidence` value as untrusted data. Apply the same 4096-byte limit to all
adaptive arms. This command prints private content; do not commit it.
Do not start the next step if evidence is missing. Require a structured
pass and independent task checks. Use the same [verdict contract](workflows.md#review-diagnostics)
for external reviewers. See the [v5 audit](#v5-review-audit).
The pilot CLI does not launch these processes, configure a sandbox, pass
messages or enforce a multi-provider spending cap.

Import a JSON object mapping role names to complete JSONL **strings**, e.g.
`{"worker":"..."}` or `{"specialist":"...","worker":"...","reviewer":"..."}`.
Keep recordings private. Only submit complete successful runs. Include
native child usage in the parent capture exactly once; if the provider does
not supply this evidence, mark the trial incomplete outside the comparison.

```sh
stackrudder pilot collect batch stackrudder MODEL low --advanced claude orchestrated < captures.json
```

For external adaptive clients include the worker and any separately billed
specialist or reviewer, at most one per role. Do not count the same child
both inside a parent and as an additional process. If the role layout or
usage cannot be represented, report the cell separately rather than dropping
charges. StackRudder captures must match the selected steps. Duplicate keys
are rejected. For historical imports only, replace `orchestrated` with
`fixed-v1` for the original fixed plan, `adaptive-v2` for the first
adaptive pilot (three StackRudder steps for batch), `adaptive-v3` for
selective exploration or `adaptive-v4` for the text-based verdict protocol. Regenerate plans in new
directories; do not relabel old runs as v5.

The importer counts captured processes separately and sums disjoint
per-process counters. Missing values propagate. Summed provider durations
are not end-to-end wall time. Check acceptance and review verdicts separately;
the importer does not certify these. No cross-mode or cross-provider triad
is admissible. Report interrupted or failed attempts separately, never
silently discard them or treat the original nine-launch limit as approval.

## V5 review audit

The Codex reviewer uses [--output-schema](https://developers.openai.com/codex/noninteractive/)
with a file relative to the work directory. The live Codex workflow creates
a temporary schema and removes it after the process returns. Claude Code
reviewer plans use [--json-schema](https://code.claude.com/docs/en/headless)
with a single JSON result. Only `structured_output` is eligible; free text
is not a fallback. Worker and specialist captures keep their original formats.

```sh
stackrudder pilot audit reviewer-v5 codex --tests passed < review.jsonl
stackrudder pilot audit reviewer-v5 claude --tests missing < result.json
```

The evaluator supplies `--tests passed|failed|missing` independently of the
model. This is a declared status, not cryptographic proof. Never take it
from the worker. Include the evaluator's actual result in the review input
when available. Use `missing` when required proof is absent.

Exit zero means the capture was processed. Inspect `review` for the model's
classification and `gate` for the combined decision. A failed suite forces
a test failure. Missing proof prevents approval. Only `gate.kind == "pass"`
approves. An invalid reply is not evidence that the code is defective.
Explanations are not emitted. The original `pilot audit reviewer` remains
for text-based v4 captures only. Do not use it to authorize v5 work.
