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
