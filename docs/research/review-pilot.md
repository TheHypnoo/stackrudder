# Read-only review pilot · 2026-12-29

**All four configurations identified the same boundary bug and accepted both
correct examples.** That is one defect and two negative controls per arm,
not evidence that the tools are equally effective in general.

| Client | Launch | Correct | False positives | Median wall time | Total reported usage |
| --- | --- | ---: | ---: | ---: | ---: |
| Claude Code | Native | 3/3 | 0/2 | 1.810 s | $0.06950 |
| Claude Code | StackRudder | 3/3 | 0/2 | 2.163 s | $0.12185 |
| Codex | Native | 3/3 | 0/2 | 4.233 s | 38,236 tokens |
| Codex | StackRudder | 3/3 | 0/2 | 3.602 s | 38,232 tokens |

Claude's reported cost at API prices was higher with the wrapper. It is
not an invoice. Codex reported tokens, not dollars. Its totals include
cached input once (22,272 cached tokens per arm). Do not combine costs or
token counts across clients.

## What was measured

StackRudder `132234c` on macOS ARM64. Claude Code 2.1.358 reported
`claude-opus-5-6` for the `opus` alias. Codex 0.180.0 was asked for
`gpt-6.3-astra`; usage events do not attest the model. Both used medium
effort. Each client saw three short, self-contained Go functions:
a queue with an off-by-one error, a correct half-open interval and a
correct remaining-capacity calculation.

Each case ran once per client and launch mode in a new temporary directory,
alternating which mode went first. The clock includes CLI startup, network
and inference. The prompt forbade tools and required one classification.
No retries, edits, project context, delegated work or automatic final checks.
Personal client configuration and cache reuse can affect results. In
particular, the almost identical Codex input counts do not establish which
instructions were applied. This measures a constrained launch, **not**
StackRudder's independent reviewer or end-to-end coding performance.

## Reproduce

Read the [12 sanitized observations](review-pilot.jsonl) without a provider:

```sh
python3 scripts/review-pilot.py --report docs/research/review-pilot.jsonl
```

[The script](../../scripts/review-pilot.py) includes the prompts, expected
answers, controls and scoring. Invalid replies aren't counted as successes
or as correct negative controls. A new live run consumes quota. First verify
both native CLIs, account settings and billing; put the real clients ahead
of wrapper links on PATH. Use a fresh results file.

```sh
python3 scripts/review-pilot.py --live --binary /path/to/stackrudder --output results.jsonl
```

The runner caps Claude at $1 per invocation. There is no equivalent dollar
cap for Codex. It stops a failing client rather than retrying. Keep new
observations separate and record the binary revision and client versions.
