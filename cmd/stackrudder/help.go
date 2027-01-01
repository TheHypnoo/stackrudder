package main

const usage = `StackRudder adds tracked work and independent checks to your coding client.

Start
  stackrudder claude [--with SERVER,...] [ARGS...]
  stackrudder codex [ARGS...]
  stackrudder opencode [ARGS...]      Experimental; choose a reviewer explicitly
  stackrudder                         Open the terminal interface

Inspect
  stackrudder work [show]             Task help or the current plan
  stackrudder usage [DAYS]            Recent activity (default: 7 days)
  stackrudder checked REV             Did the last check of this Git tree pass?
  stackrudder merge [PR COMMIT]       Merge that commit once its CI passes, or list
  stackrudder review PR [--trust]     Review a pull request without checking it out

Set up
  stackrudder set [--project] [NAME VALUE]
  stackrudder doctor                  Check clients, settings and hooks
  stackrudder install [--servers]     Optional client links and server setup
  stackrudder update                  Install the newest release
  stackrudder uninstall               Remove links and servers added by StackRudder

More: stackrudder help session | stackrudder help research`

const sessionHelp = `Inside a StackRudder session (these commands can consume quota):
  stackrudder review                Request a check at stop; open work gets a partial review
  stackrudder review --session      Also approve later risky changes without asking again
  stackrudder review status         Show this session’s request, progress or last result
  stackrudder accept [PROBLEM]     Keep a problem you decided to leave, or list them
  stackrudder worker INSTRUCTIONS   Hand a task to the other client
  stackrudder mcp [--write] SERVER REQUEST
Claude's MCP helper reads by default. --write or STACKRUDDER_MCP_WRITE allows changes.
For task commands, run stackrudder work.`

const researchHelp = `Research commands (see docs/research):
  stackrudder replay [--summary] < events.json
  stackrudder compare < trials.json
  stackrudder plan < request.json
  stackrudder collect request.json < events.jsonl
  stackrudder session init DIR LIMIT
  stackrudder session status DIR
  stackrudder run (--live|--live-write) DIR WORKSPACE < request.json
  stackrudder route < workflow.json
  stackrudder check WORKSPACE < checks.json
  stackrudder pilot (prepare|verify) DIR MODEL EFFORT [--advanced PROVIDER MODE]
  stackrudder pilot (plan|collect) TASK CLIENT MODEL EFFORT [--provider codex|claude]
  stackrudder pilot collect TASK CLIENT MODEL EFFORT --advanced PROVIDER MODE < captures.json
  stackrudder pilot forecast (trace|retry|batch|all)
  stackrudder pilot handoff < previous-answer.txt
  stackrudder pilot audit reviewer-v5 PROVIDER --tests passed|failed|missing < capture
  stackrudder pilot audit (TASK|reviewer) PROVIDER < events.jsonl
  stackrudder observe < events.jsonl
  stackrudder session init-db DIR LIMIT
  stackrudder session history DIR
  stackrudder workflow (--live|--live-write) DIR WORKSPACE < workflow.json
  stackrudder bench run --live DIR GENTLE_FILE MODEL EFFORT REPEATS CAP_USD [--tasks DIR] [--arm ARM[,ARM...]] [TASK...]
  stackrudder bench report < results.jsonl

Only live commands start clients and consume quota. Use --live-write for edits.
Bench runs = tasks × selected arms × repeats. CAP_USD applies per run.
Handoff output may contain sensitive evidence. Forecasts do not enforce limits.`
