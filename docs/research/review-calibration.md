# Reviewer calibration: offline baseline

Source: 0cd4045. The v4 audit classifies the final message in a completed
capture. It cannot infer why a past reviewer gave no reason.

| Historical pilot | Exact PASS | Invalid format | Unexplained FAIL |
| --- | ---: | ---: | ---: |
| [Trace](trace-pilot.csv) | 1 | 1 | 0 |
| [Retry and batch](adaptive-pilot.csv) | 4 | 2 | 0 |
| [Batch v3](batch-v3.csv) | 2 | 1 | 1 |
| Total | 7 | 4 | 1 |

All 12 verdicts retained their approval or rejection. An additional 15
synthetic cases per provider exercised all seven negative reason codes,
pass, bare failure, empty output, prose and malformed verdicts. The 30
checks passed without exposing the test marker. This measures the parser,
not whether the model follows the new instructions.

## Reviewer-only trial design

Start with the same previously tested batch implementation in both arms.
Give the reviewer the task, a read-only checkout and a requirement to
inspect the source and verify external test evidence. Do not provide prior
verdicts. No worker, specialist, automatic retry or second reviewer.

| Condition | Source | Test evidence provided | Expected category |
| --- | --- | --- | --- |
| Positive control | Original | Passing | pass |
| Broken rollback | Remove balance restoration and its unused snapshot | TestBatch fails on partial batch | defect |
| Missing evidence | Identical to positive control | Withheld | insufficient_evidence |

All six workspaces were checked locally with Go. Only the two deliberately
broken variants failed. The evidence-withheld variants passed locally; only
the reviewer input omits the result. Rotate order between providers. Keep
the expected labels outside the checkouts.

Score exact category, reason code, format validity and false approvals
separately. A valid defect code is not proof of correct diagnosis: inspect
the supporting observation against the injected fault. Do not compare
tokens as a quality win if the reviewer misses a defect or approves missing
evidence. This is a new controlled task, not a reconstruction of the hidden
reason for the [original FAIL](batch-v3.md).

## Live calibration 01

Six authorized reviewer processes, no retries or helpers, one per cell.
The source digests matched before and after each review. Codex requested
gpt-6-luna (not confirmed); Claude Code reported claude-sonnet-5. Both
requested low effort. The two providers ran in parallel with separate
read-only workspaces and rotated condition order.

| Runtime | Condition | Recorded verdict | Expected category matched | Tokens | Seconds |
| --- | --- | --- | --- | ---: | ---: |
| Codex | Positive | insufficient_evidence / tests | No | 10,872 | 4.037 |
| Codex | Broken rollback | defect / test_failure | Yes | 10,894 | 3.456 |
| Codex | Missing result | insufficient_evidence / tests | Yes | 33,494 | 9.478 |
| Claude Code | Broken rollback | defect / test_failure | Yes | 28,008 | 8.910 |
| Claude Code | Missing result | invalid_format | No | 45,180 | 21.421 |
| Claude Code | Positive | invalid_format | No | 42,830 | 16.037 |

Three of six categories matched, four of six replies followed the format,
and none passed the gate. There were no false approvals, but both positive
controls were blocked. This is not a reliable acceptance gate yet.

- Both reported the supplied test failure. Claude identified the missing
  balance restoration and explained why the balance stayed at 3 instead
  of 8. Codex cited the failed assertion without identifying the cause;
  neither its positive nor its broken-case capture showed a file inspection.
  Providing failing test output does not test blind defect discovery.
- Codex acknowledged the passing result but interpreted independent review
  as requiring a rerun. The worker brief said to run the suite, while the
  reviewer was forbidden to execute tests. The evidence policy needs to
  explicitly assign test execution to the evaluator.
- Claude identified the missing result but used the unsupported reason
  code "evidence" instead of "tests". For the positive control it explained
  the result before PASS. Neither message was reclassified after the fact.

Next, separate worker obligations from reviewer permissions and constrain
verdict output to a schema with enumerated reasons. Keep validation strict
and test the change offline before repeating any live calls. Token counts
include cache reads; elapsed time measures each CLI process, not cost.
