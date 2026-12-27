# Batch pilot: selective exploration

Source 15ce9d5. [12 observations](batch-v3.csv) compared with the batch
subset of [the prior pilot](adaptive-pilot.csv). One observation per cell.
The model, effort, order and starting fixture were held fixed within each
runtime. This was not a randomized or repeated estimate.

## StackRudder, adaptive mode only

| Runtime | v2 tokens | v3 tokens | Change | v2 seconds | v3 seconds | Review v2 → v3 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| Codex | 142,244 | 104,854 | −26.3% | 81.636 | 33.428 | PASS → FAIL |
| Claude Code | 118,426 | 102,970 | −13.1% | 32.960 | 20.300 | Invalid format → PASS |

Both plans dropped the specialist and kept the independent reviewer. No
handoff was clipped: the worker messages sent to StackRudder reviewers were
438 and 312 encoded bytes respectively. The 4096-byte cap cannot explain
the differences. Worker and reviewer consumption varied between runs too.
Token totals include cache reads and do not measure cost or quota.

## Current controls

| Runtime | Client | Direct tokens | Adaptive tokens | Direct seconds | Adaptive seconds |
| --- | --- | ---: | ---: | ---: | ---: |
| Codex | Native | 58,526 | 59,364 | 23.290 | 20.757 |
| Codex | Gentle AI | 377,085 | 460,649 | 38.054 | 52.086 |
| Codex | StackRudder | 71,042 | 104,854 | 22.822 | 33.428 |
| Claude Code | Native | 74,376 | 86,618 | 12.995 | 16.184 |
| Claude Code | Gentle AI | 186,701 | 280,413 | 13.264 | 30.252 |
| Claude Code | StackRudder | 59,812 | 102,970 | 11.181 | 20.300 |

All 12 solutions passed the original tests and independent checks for
rollback, retries, preexisting and duplicate IDs, invalid amounts and empty
batches. Original tests and module files matched the reference. Tests ran
on separate copies after inspecting the changes. Strict success was 8/12:

- The Codex StackRudder reviewer returned FAIL without a reason. The
  functional tests do not establish that the reviewer was wrong.
- The Claude native reviewer returned prose with its verdict rather than
  an exact verdict. Claude Gentle AI created two additional registry files
  under .atl in each mode.

The [bounded protocol](pilot.md) used 7 Codex and 9 Claude processes,
including 4 reviews. No retries. Codex native and Gentle AI did not request
reviews. Both Claude baselines did. Delegation was mediated externally,
not through unrestricted native child processes. Each direct cell had
one slot; each adaptive cell had three. Unused slots were not transferred.

Codex requested gpt-6-luna but did not confirm the model. Claude reported
claude-sonnet-5. Both used low requested effort. Providers ran concurrently,
with Codex adaptive first and Claude direct first. Times sum child process
durations, excluding external validation. Compare within each provider only.

Before spending more, make negative verdicts diagnosable. Distinguish a
specific defect from insufficient evidence without relaxing the acceptance
gate. Preserve the historical verdicts and test the protocol offline.
