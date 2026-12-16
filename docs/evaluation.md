# First evaluation

**First slice:** replay a synthetic worker launch and a provider response locally. Report the requested model, observed model and missing evidence separately. A repeated event must not inflate counts. A launch without a matching response must remain unresolved. Do not infer the executed model from a default setting.

## Synthetic checks

Run `go test ./...` from the repository root. To inspect one report, run
`go run ./cmd/stackrudder replay < examples/interleaved.json`.

| Input in `examples/` | Expected CLI result |
| --- | --- |
| `replay.json` | Two launches despite a repeated response. The observed model differs from the request for the first launch. |
| `interleaved.json` | Three launches in launch order despite a duplicate launch and an early response. Only the launch with an observed model resolves. |
| `conflict.json` | Reject two different responses for one launch. |
| `orphan.json` | Reject a response whose ID matches no launch, even when another launch is pending. |
| `origins.json` | Four unique launches, three observed models, two comparable pairs and one mismatch (host). The unattributed launch remains unresolved. |

Both rejected inputs produce a diagnostic on stderr, exit code 1 and no partial report on stdout.

For mixed origins, check that each count in the summary equals the sum of
that count across groups. Compute overall coverage from total resolved and
total launches, not the mean of group percentages. These are launch counts,
not token or subscription quota measurements.

## Why start here?

An earlier audit found that some launches did not specify a model. Only a subset could be linked to provider logs. This suggests an opportunity to improve routing, not proof of waste. Distinguish host dispatches from native subagents and automatic reviews.

## Comparison protocol

`stackrudder compare` reads one JSON array with exactly one trial each for
`native`, `gentle_ai` and `stackrudder`. Each trial contains a `client`,
an `events` array in replay format and a `controls` object. Launch IDs are
local to each trial. The six required control strings must match exactly:
`task`, `snapshot`, `model`, `effort`, `checks` and `safety`. Use stable
identifiers for the task definition, source revision, acceptance suite and
permission policy. The command checks declarations, not actual enforcement.

An explicit request or observation differing from the fixed model rejects
the entire input. Use replay instead to investigate routing differences.
Missing observations are not filled from controls: `model_evidence_complete`
is false if any launch is unresolved or any trial has no launches.
The reports summarize supplied evidence. They do not execute acceptance
checks, estimate costs or pick a winner.

Synthetic examples in `examples/comparison/`:

- `lookup.json`: read-only lookup with complete observations.
- `bug.json`: missing StackRudder response; the two baseline responses must not resolve it.
- `feature.json`: duplicate launch records and different origins, one launch per trial.
- `measured.json`: fewer tokens but a regression despite passing the task checks.

### Optional trial measurements

Supply one `measurements` object per measured trial, not per launch or
retry. Include all attempts. Omit unknown fields or use `null`; zero is an
observation. Counters are integers from 0 to 4,294,967,295.

| Fields | Meaning |
| --- | --- |
| `elapsed_ms`, `retries`, `interventions` | Wall time in milliseconds, additional attempts and human interventions. |
| `workers`, `tool_calls` | Observed workers and tool invocations. Neither is inferred from launch counts. |
| `accepted`, `regressions`, `extra_edits` | Boolean task acceptance, regression count and edits outside the requested scope. |
| `cached_input_tokens`, `uncached_input_tokens`, `output_tokens`, `reasoning_tokens` | Disjoint input buckets, total output and the reasoning subset of output. |

Normalize provider counters before comparison. Total tokens are cached input
plus uncached input plus output. Missing any of these makes the total unknown.
Reasoning is never added again and cannot exceed known output. Do not mix
weekly quota readings into these counters.

Quality is `failed` for rejected work or any regression, `passed` for
accepted work with zero confirmed regressions, and `unknown` otherwise.
Extra edits are a separate signal. Model evidence completeness is independent.

`stackrudder_minus_baseline` subtracts each baseline from StackRudder when
both provide measurements. A negative elapsed time means faster; a positive
regression count means more regressions. A missing operand produces a null
difference. Without measurements the original report is unchanged.

### Live evaluation (not run by the CLI)

1. Establish isolated native and Gentle AI baselines with equivalent safety rules. Compare StackRudder against both. Keep the existing installation untouched.
2. Start with a read-only lookup, a reproducible bug and a bounded feature. Fix the source snapshot, task, model, effort and acceptance checks. Change routing in a separate experiment.
3. Measure correctness, regressions, extra edits, elapsed time, retries, interventions, workers and tool volume. Separate cached and uncached input, output and reasoning. Respect each provider's accounting conventions; do not double count subsets.
4. Report weekly quota readings separately from token counts. Do not attribute a shared quota change to one task without supporting evidence.
5. Replay checks policy decisions, not alternative model quality. Only run live comparisons with an explicit budget and user approval. Repeat in varied order and report uncertainty.

Reject savings obtained by weakening checks or permissions. If the native baseline is as good, require evidence before adding another layer.

Reference: [GitHub's Copilot evaluation process](https://github.blog/ai-and-ml/generative-ai/how-we-evaluate-models-for-github-copilot/).
