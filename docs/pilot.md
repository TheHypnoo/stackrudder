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
