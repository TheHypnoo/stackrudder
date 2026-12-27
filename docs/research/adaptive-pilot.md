# Adaptive pilot 01: retry and batch

Source: e77a143. [Sanitized per-cell measurements](adaptive-pilot.csv).
All 24 workspaces passed both functional suites. This pilot does not show
a general advantage over the native clients. Do not equate aggregate tokens
with money or subscription quota.

| Runtime | Client | Processes | Tokens | Process seconds | Strict |
| --- | --- | ---: | ---: | ---: | ---: |
| Codex | Native | 4 | 210,785 | 67.269 | 4/4 |
| Codex | Gentle AI | 4 | 1,806,261 | 135.142 | 4/4 |
| Codex | StackRudder | 6 | 331,830 | 133.721 | 4/4 |
| Claude Code | Native | 6 | 309,124 | 52.790 | 3/4 |
| Claude Code | Gentle AI | 6 | 890,973 | 87.549 | 0/4 |
| Claude Code | StackRudder | 6 | 285,057 | 75.139 | 3/4 |

Each row sums two tasks in two modes. Relative to native, StackRudder
used 57.4% more tokens and 98.8% more time on Codex. On Claude it used
7.8% fewer tokens but 42.3% more time. One run per cell cannot establish
a repeatable saving. Codex did not attest its model; Claude reported
claude-sonnet-5. Effort was requested as low throughout.

## What the extra steps bought

| StackRudder | Direct tokens | Adaptive tokens | Direct seconds | Adaptive seconds |
| --- | ---: | ---: | ---: | ---: |
| Codex retry | 59,231 | 71,179 | 14.614 | 16.245 |
| Codex batch | 59,176 | 142,244 | 21.226 | 81.636 |
| Claude retry | 45,285 | 61,517 | 11.107 | 20.442 |
| Claude batch | 59,829 | 118,426 | 10.630 | 32.960 |

StackRudder ran one worker for retry in both modes. All 12 retry solutions
removed the same premature ID assignment. On batch the adaptive specialist
and reviewer together used 67,363 tokens on Codex and 71,023 on Claude.
Neither uncovered a functional failure in these fixtures. The Codex worker
alone took 59.030 seconds, so the latency difference is not just helper cost.
Test a worker-plus-reviewer route without the specialist before using three
steps by default. Keep high-risk review mandatory.

## Checks and exceptions

The starting retry test failed and batch lacked ApplyBatch. After inspecting
the changes, the evaluator ran the original Go tests in separate copies,
then additional checks for zero, negative and excessive debits, retry after
failure, duplicate IDs, prior history, rollback of balance and IDs, empty
batches and retry after rollback. Original tests and module files matched
their references. These checks cover sequential behavior, not concurrency.

Strict success additionally requires no unrelated files and, when requested,
an exact PASS verdict. Both Claude native and Claude StackRudder batch
reviewers added prose before PASS. The code passed but these verdicts did
not. All four Claude Gentle AI cells created two .atl registry files. These
are tooling artifacts, not functional failures. Git metadata was excluded.

## Limits of this comparison

- The [pilot](pilot.md) had 12 direct and 12 adaptive cells. Each direct cell
  allowed one process, each adaptive cell up to three. No retries. Actual:
  14 Codex and 18 Claude processes, including helpers, out of 24 each.
- The external coordinator enforced the budget. Built-in agents were disabled
  consistently. In adaptive mode native and Gentle AI could elect to investigate
  first and hand off to a worker, or request a read-only review after edits.
  StackRudder used its precomputed decisions. No external client requested a
  handoff; Claude native and Gentle AI requested review on both tasks. This
  measures bounded routing, not unrestricted provider-native delegation.
- Independent Git roots, separate profile directories and fresh Gentle AI
  memory per cell. Codex used workspace-write for workers and read-only for
  helpers. Claude used file tools only and no external MCP servers. Cross-runtime
  comparisons are not controlled. The evaluator was responsible for testing.
- The providers ran concurrently. Mode order reversed between tasks. Times
  sum child process wall time, excluding setup and external checks. Cache
  warmth and variable service latency remain confounders. Raw logs are private.
