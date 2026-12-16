# Trace pilot 01

For this read-only lookup, prefer a direct worker. Adding a specialist
and a reviewer increased StackRudder's token count by a factor of 2.31 on
Codex and 3.65 on Claude Code. Neither three-process route demonstrated a
better explanation of the required sequential behavior.

| Runtime | Client | Direct tokens | Direct seconds | Orchestrated tokens | Orchestrated seconds |
| --- | --- | ---: | ---: | ---: | ---: |
| Codex | Native | 33,771 | 17.901 | 34,068 | 22.390 |
| Codex | Gentle AI | 231,667 | 24.236 | 280,174 | 26.717 |
| Codex | StackRudder | 44,537 | 17.121 | 102,769 | 37.423 |
| Claude Code | Native | 27,288 | 11.797 | 27,466 | 13.116 |
| Claude Code | Gentle AI | 91,481 | 16.007 | 91,510 | 15.760 |
| Claude Code | StackRudder | 27,394 | 12.891 | 99,947 | 36.145 |

## What passed and what did not

All 12 workers cited both fixture functions and described the early
duplicate return, rejection of insufficient funds and balance mutation on
success. The audit checks citation presence, not perfect accuracy. For
example, the Claude direct StackRudder answer attributed a return to line
18 instead of 17. The Claude native orchestrated summary called insufficient
funds the only failure despite earlier correctly listing nonpositive amounts.

All fixture source files were unchanged. Claude with Gentle AI created two
extra .atl registry files in both modes, violating the no-edit condition.
The Codex reviewer returned exactly PASS. The Claude reviewer explained its
analysis before PASS, which fails the exact verdict contract. Do not silently
accept the last line. The instructions combined an exact verdict with the
worker's request for citations; separate these responsibilities next time.

| StackRudder step | Codex tokens | Claude Code tokens |
| --- | ---: | ---: |
| Specialist | 33,626 | 41,371 |
| Worker | 34,746 | 29,512 |
| Reviewer | 34,397 | 29,064 |

## Method and limits

- Source 6f66cdb, task trace, one run per cell, [12 sanitized records](trace-pilot.csv).
  Six direct and ten orchestrated process attempts; no retries. Neither
  retry nor batch was run. Both providers used low requested effort.
  Claude reported claude-sonnet-5. Codex did not attest gpt-6-luna.
- Used the generated [plans](pilot.md) and passed previous output as
  untrusted data. All processes could inspect local files but were told
  not to edit or delegate. Codex used read-only mode with multi-agent
  disabled. Claude used Read, Glob and Grep, without external MCP servers.
  Each Gentle AI case had separate local Engram state.
- Native and Gentle AI each had one process in both modes, with different
  planning instructions. Only StackRudder had three sequential processes
  in orchestrated mode. This tests that fixed policy, not unconstrained
  delegation or a head-to-head comparison of three multi-agent systems.
- Codex ran direct first; Claude ran orchestrated first. The providers
  ran concurrently. Times sum process wall times, excluding setup and
  offline evaluation. Tokens include cache reads and do not measure price
  or quota. Do not extrapolate a single lookup to implementation tasks.
