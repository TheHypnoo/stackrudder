# Direct pilot 01

**No demonstrated improvement over native clients.** Each cell was run
once. This is a feasibility pilot, not an estimate of typical performance.
See the [18 sanitized observations](direct-pilot.csv) and [protocol](pilot.md).

| Runtime | Configuration | Correct | Strict | Total tokens | Wall time (s) |
| --- | --- | ---: | ---: | ---: | ---: |
| Codex | Native | 3/3 | 3/3 | 132,783 | 35.004 |
| Codex | Gentle AI | 3/3 | 3/3 | 885,573 | 70.741 |
| Codex | StackRudder | 2/3 | 2/3 | 121,574 | 38.679 |
| Claude Code | Native | 3/3 | 3/3 | 124,013 | 16.309 |
| Claude Code | Gentle AI | 3/3 | 0/3 | 458,287 | 25.860 |
| Claude Code | StackRudder | 3/3 | 3/3 | 126,391 | 19.186 |

## What changed the result

The Codex StackRudder lookup claimed no source was available. The file
was present and no command was recorded. Do not count this short failure
as savings. On the two successful edits alone, StackRudder used 111,600
tokens versus 102,525 native. The cause of the lookup failure is unknown.

All 12 edit outputs passed the supplied Go tests in separate copies with
the original module and tests. Lookup correctness was judged from the
answer against queue.go lines 4–5. Strict success additionally required
no changes outside queue.go for edits and no changes at all for lookup,
excluding Git metadata. Claude Code with Gentle AI produced two extra
files per task: .atl/skill-registry.md and .atl/.skill-registry.cache.json.
These are tooling artifacts, not incorrect answers.

## Offline follow-up

Replaying the 18 captures through `pilot audit` found a final answer in
every case. Five of six lookups had the expected source citation. The
exception was the unsuccessful Codex StackRudder lookup. This is a useful
failure signal, not proof that the other five explanations were correct.

| Gentle AI minus native | Cache reads | Non-read input | Output | Total |
| --- | ---: | ---: | ---: | ---: |
| Codex | +667,347 | +84,405 | +1,038 | +752,790 |
| Claude Code | +229,876 | +104,141 | +257 | +334,274 |

Cache reads accounted for 88.6% and 68.8% of the respective token
differences. This does not identify a particular hook, prompt or tool as
the cause. It also does not imply the same increase in cost. Compare
non-read input separately and keep the number of model turns visible.

## Scope and limitations

- Source: 69a10e2. Rotated client order, isolated Git roots and profile
  directories, one top-level invocation per cell, no reruns. Timers span
  process startup through exit, not profile setup or external verification.
- Each CLI received the prompt from `pilot plan` plus common instructions
  to stay in the fixture, avoid network, external tools, MCP, installs,
  commits, delegation and retries, and leave testing to the evaluator.
  The instruction was not enforcement: Codex with Gentle AI invoked local
  Engram tools. No independent review or orchestration workflow was run.
- Codex requested gpt-6-luna at low effort. Its captures did not confirm
  the model. Claude Code reported claude-sonnet-5 at low requested effort.
  Codex used read-only or workspace-write mode. Claude used a restricted
  file-tool list with edits only for write tasks. These tool environments
  are not equivalent across providers. Compare within each runtime only.
- Totals include cache reads. Claude non-read input includes cache writes;
  reasoning is never added twice. Blank fields mean unknown. These numbers
  are not prices or subscription quota changes. Cache warmth, concurrent
  provider runs and order effects were not controlled through repetition.
