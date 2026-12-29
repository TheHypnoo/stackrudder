# Guide

Everything StackRudder does, in detail. The [README](../README.md) has the overview.

## Setup and everyday commands

Arguments go to the client unchanged, for example `stackrudder claude -p "..."`.
StackRudder reads your configuration and never changes it: start `claude` or `codex`
as usual to work without StackRudder. Windows is not supported yet.

Programs that run the client themselves, such as Orca, t3code or an Agent SDK app,
use StackRudder through a link named after the client. `stackrudder install` creates
`~/.stackrudder/bin/claude` and `~/.stackrudder/bin/codex`; point the program's client
path at one, or put the directory first in `PATH` as the command shows. The same
directory gets a `stackrudder` link, so its commands work even when the program was
built outside `PATH`.
`stackrudder install --servers` also adds, to each client that lacks them, the memory
and code servers the instructions use (`engram` and `codegraph`, when installed) and
Context7 for current library docs. `stackrudder uninstall` removes exactly what
install added and leaves your other links and servers alone.

The link finds the real client further along `PATH`. The program's own
`--settings`, `--append-system-prompt` and `--agents` are joined with StackRudder's,
and `codex app-server` works the same way. Clients that a session starts itself,
such as the final reviewer, run without the layer.

Instructions come in layers. The core applies to everyone. Your own
`~/.claude/CLAUDE.md` or `~/.codex/AGENTS.md` adds personal rules, such as
"commit, push and open the pull request without asking". The repository's
`CLAUDE.md` or `AGENTS.md` adds project rules.

With Claude Code, your plugins, skills, MCP servers, hooks and permissions stay.
The session adds deny rules for common secret files and for git commands that
discard work, such as `git reset --hard` and `git clean`, and leaves out commit
attribution. Type `/context` to inspect what was loaded.

`stackrudder` with no arguments, in a terminal, opens an interface with a menu of four
screens: the tracked work of each checkout with its tasks, the final checks with their
outcome and cost, the settings and the installation. Enter opens and esc goes back. The settings come in sections, such as
Final check and MCP servers, each named in plain words with what its default does;
enter offers the values to choose from, the MCP servers you have to tick, and Other for
a value of your own, such as a Codex model; only paths are typed. `p` switches between
the values for all projects and those of the current one. The installation screen
installs, installs with the MCP servers and uninstalls after asking, and adds or removes
each link and server on its own; removing one leaves what you added yourself. The first
time, before anything was set, it walks you through the installation, when the final
check runs and who reviews; `n` goes on and esc skips the rest.
`stackrudder doctor` prints the same checks, plus whether Codex runs the hooks and whether
the settings files can be read, and fails when something is wrong.
`stackrudder usage [DAYS]` tells how the sessions of the last days went, 7 by default:
requests, how many were interrupted by a new request before they ended, the agent's
working time, the cost Claude Code reports at API prices or Codex's tokens, and the
checks. It reads only StackRudder's own records and the session transcripts on this
machine, and sends nothing anywhere. Sessions in a folder outside Git are not counted.
In Claude Code, the status line adds one line under yours with the tasks of the tracked
work and a risky change that waits for its check.

## Other systems are off in the session

Another system installed in your clients, such as Gentle AI, would do StackRudder's
job a second time. Its parts stay installed and are off only in StackRudder's sessions:
its marked blocks in your instructions (your own text is kept), the command its hooks
run, its output style, its agents and its skills. Codex cannot skip its global
instructions file, so when that file has such blocks the session runs from
`~/.stackrudder/codex`, which holds your text and links to the rest of your `~/.codex`:
the sign-in, settings, servers, plugins and sessions are the same ones. Delete that
directory to remove it. In Codex, skills stay on when your `config.toml` has its own
`skills.config` list, which the session would otherwise replace.

StackRudder knows Gentle AI. Describe any other system in `~/.stackrudder/systems.json`
(or `$STACKRUDDER_HOME/systems.json`); paths are relative to your home directory:

```json
[{
  "name": "My setup",
  "detect": ".my-setup",
  "block": "my-setup",
  "command": "my-setup",
  "styles": ["My style"],
  "agents": ["my-reviewer"],
  "skills": ["my-skill"],
  "skillsFrom": {"file": ".my-setup/state.json", "key": "skills"}
}]
```

A system counts as installed when `detect` exists or your instructions contain its
blocks, written `<!-- my-setup:id -->` … `<!-- /my-setup:id -->`. Every field but
`name` is optional.

## Each piece of work goes to the right model

In `stackrudder claude` the model decides, piece by piece, who does the work. It does
it itself by default, and hands work to a `worker` agent on a cheaper model only when it
does not fit in the conversation or splits into three or more independent pieces in
different files: Haiku to read, search, summarize or move data, never to write code, and
Sonnet for code whose design is decided. Anthropic measured forced delegation as costlier
with no gain, and a cold worker rereads what the session already has. The worker starts with the programming
tools only, without your MCP servers and skills. If you would rather have the best model
everywhere, set Models used to `best` in the interface: the worker, every reviewer,
`stackrudder worker` and the MCP helper then run on Opus in Claude and the newest Astra in
Codex, and the session hands work off only when it does not fit or runs in parallel.

Claude's own advisor tool, which lets the model consult a stronger one at a hard decision,
is off unless you set `STACKRUDDER_ADVISOR`. On 37 real fixes, a Haiku session with an Opus
advisor cost three times as much and solved no task more. An `advisorModel` in your own
settings is left as it is.

In `stackrudder codex` the same split happens while you use an Astra model, with the
newest Sol your account offers as the worker. It needs StackRudder's hooks, because only
they know which model runs, so `codex exec` does not do it.

One session can also use the other client. When you ask for it, the model runs
`stackrudder worker 'brief'`, which hands a decided change to Codex on its newest Sol
in a Claude session, or to Claude on Sonnet in a Codex one. It works in the same folder,
without your MCP servers, for up to 30 minutes, and its edits are checked with the rest of
the session's change when the session stops.

In the one change of about 150 lines that was measured, delegating halved what Opus wrote
but did not lower the cost, because most of it was the context that Opus loads at the
start. That is why small pieces stay with the model that understood them.

## MCP servers are loaded on request

Claude Code already defers the definitions of MCP tools, but it still loads the name of
every tool and the instructions of every server in each session. `stackrudder claude`
leaves your servers out and gives the model only their names. With about 20 servers that
took the start of a session from 51k to 31k tokens.

- **To read**, the model runs `stackrudder mcp sentry 'question'`: a separate Claude on
  Haiku, with that server alone, answers in a few seconds for less than a cent in the
  trials. Only the answer enters your session. Claude asks you before it runs, unless you
  have allowed it. The helper cannot change anything: Claude Code blocks there every tool
  that its server does not declare read-only, even one your settings allow.
- **To change something**, or for a server that does not declare which tools only read,
  the model runs `stackrudder mcp --write sentry 'the exact change'`. The session always
  asks you to approve that command, even if you allow `stackrudder mcp`, and then a helper
  on Sonnet with only that server's tools makes the change and reports it. No restart.
  For a server whose changes you trust, such as a design tool, list it in
  `STACKRUDDER_MCP_WRITE`, for example `pencil`: the model then makes changes there with
  the plain `stackrudder mcp pencil '...'`, which Claude asks about only like any command.
- **To work with a server at length**, load it: `stackrudder claude --with sentry`. Add
  `--continue` to resume a conversation.

A server that your own `CLAUDE.md` mentions stays loaded, and so do the ones you list in
`STACKRUDDER_MCP`, for example `engram,codegraph`. Servers from plugins are not left out
yet. Codex needs none of this: it loads its servers' tools only when they are used.

Skills stay available, with a shorter list: Claude keeps every name and the descriptions
of those you use most. If you have many, set `SLASH_COMMAND_TOOL_CHAR_BUDGET`, Claude's
own variable, to more than the 12000 characters used here.

## Long work and the final check

Both work in `stackrudder claude` and `stackrudder codex`, inside a Git project.
A home directory kept in Git does not count, because taking it whole would read
every file you have; the projects inside it still do.
Codex asks once whether you trust StackRudder's three hooks; nothing below happens
until you accept. `codex exec` and programs that use `codex app-server` skip them
without asking, so accept them first in `stackrudder codex` in a terminal; after that,
`codex app-server` runs them too. Codex asks again after an update changes a hook, and
`stackrudder doctor` says when one has not run since. Threads that Codex does not
keep, such as the ones Orca starts to name a branch, are left alone.

**Long work.** For a request with several results, the agent runs
`stackrudder work start` and the program keeps your literal messages, the tasks
and the proof of each one in `~/.stackrudder/work`, outside the repository. A
new or compacted session gets them back, and is told whether the
whole check passed on the current code. A task closes only when its check
command passed on the current code. Claude Code, not the agent, reports that result;
in Codex the program runs the check itself, inside Codex's sandbox. If the session
that does the work stops early it is told once what is missing; other sessions are
left alone. While the work lasts, the checkout shows it in `.stackrudder/work.md`, a
folder that Git ignores by itself; run `stackrudder work show` for the same, or
`stackrudder work` for help. When the work ends that file goes, the agent is asked
to save the goal, the decisions and the result in its memory, such as Engram, and the
record in `~/.stackrudder/work` stays as a backup for `STACKRUDDER_WORK_DAYS` days. In
Claude Code that request comes with your next message, so the session does not stop
again just for it; in Codex the session takes one more short turn.

**Two sessions in one checkout.** When a session starts in a checkout where another
one changed files in the last hour, the agent is told; it tells you before it changes
files itself, since both may change the same ones. A session that only read, such as
a helper thread, does not count, nor does a Claude Code session that ended.

So that work can start from your own words, the latest messages of every session are
kept in `~/.stackrudder/checks` and removed after a week without use.

**Final check.** A fresh reviewer gets your request and the change in a
disposable copy of the project. It reads first, and builds or runs tests only to
prove a suspicion. It can send the change back once, and only with a test that was
seen failing. It is offered when tracked work is complete, when the
agent declares `Risk: high`, and when sensitive paths change, such as
migrations, authentication or CI workflows. It costs about as much as a small
change, so by default it waits for you: the agent asks, and when you agree it runs
`stackrudder review` and the check runs as soon as it stops. If you choose to check the
whole session, `stackrudder review --session` also checks its later risky changes without
asking; a new session asks again. A worker that an Orca
coordinator started has nobody to ask, so its risky change is checked as soon as it
stops. A risky change you do not
check yet is kept, so a later check covers it and everything since. Ask for a review
at any time to check the current change. When the check sends a change back, the reviewer
runs its failing test again on the fix once the agent stops, and the agent hears once
more if it still fails. The copy is removed when the check ends, also when a signal ends
it; one left by a killed check is removed by the next check once no process uses it.
Besides its verdict the reviewer may give up to three notes on
maintainability, such as unclear names or duplicated logic, which never send the change
back. The agent checks each note about its own change against the code, fixes those that
hold, tells you which it dropped and why, leaves those marked "Pre-existing:"
for you, and then tells you the result in a short extra turn,
because some programs, such as Orca, do not show a hook's own message. That turn starts
with one line per result, which Claude Code and Orca show as the hook's feedback; the
rest, written for the agent, is in `for-agent.md` in the session's folder. A check that
passes without notes, or a fix that makes its failing test pass, does not take that turn:
it shows only as the hook's message and in the interface's Final checks. A check runs while its reviewer keeps
working and stops once it has done nothing for eleven minutes, longer than Claude Code lets one
command run; twenty minutes in all is the ceiling, or an hour in an Orca worker, which nobody
waits for. A check that fails or stops never blocks you. In Claude Code StackRudder picks the reviewer for each change: Sonnet at
low effort, which on ten known defects found every one that Opus found, sooner and for a
third of the cost; or the session's model at medium effort for a change to a risky path
(the built-in ones and `STACKRUDDER_RISK_PATHS`) or of more than 400 lines, not counting
ignored files and lockfiles. A Haiku session keeps Haiku. The
reviewer is the session's own client. In Codex it ignores your `config.toml`, so it
needs the standard provider, and its cost is not reported.

When there is no review and source code changed without any test file, the agent is
asked once to add a test that fails without the change, or to say why none can.
When a request changed what users see, such as `.tsx`, `.vue` or `.css` files, and the
transcript shows no browser tool used since it came, the agent is asked once to look at
it at a desktop and a phone width next to the screens around it, or to say why it cannot.
That comes first, so a request gets one of the two reminders.

In a very large change the reviewer gets the longest files, usually generated ones, cut
short, and reads the rest in its copy. Worktrees and other repositories inside the project
are left out of the change and of the copy.

Two sessions that edit the same checkout at once share their changes, so each may be
checked for the other's. Use a worktree for each.

| Variable | Effect |
| --- | --- |
| `STACKRUDDER_CHECK=auto` | Check risky changes without asking |
| `STACKRUDDER_CHECK=always` | Check every code change |
| `STACKRUDDER_CHECK=off` | No final check, reminders or restored work |
| `STACKRUDDER_REVIEWER` | Who checks the change: `claude`, `codex` or `both` at once. By default it is chosen for each change: the session's own client for a usual one, and both for a risky or large one and at the end of tracked work, when the other client is installed, since each finds defects the other misses. With both, a defect either one proves sends the change back, and the review model applies only to the session's client |
| `STACKRUDDER_REVIEW_MODEL` | Model for the reviewer; chosen for each change by default (see above) |
| `STACKRUDDER_WORKER_MODEL` | Model of the worker: by default `sonnet` in Claude and the newest Sol in Codex; `off` stops delegation |
| `STACKRUDDER_MODELS` | `best` puts every reviewer, worker and helper on the best model, Opus in Claude and the newest Astra in Codex, instead of a cheaper one where that was measured to lose nothing; a model set for one of them still wins |
| `STACKRUDDER_OTHER_MODEL` | Model of the other client, Codex in a Claude session or Claude in a Codex one, when it reviews or works for the session; by default Opus or the newest Codex model to review, and Sonnet or the newest Sol to work |
| `STACKRUDDER_HELPER_MODEL` | Model of the helper behind `stackrudder mcp`; by default Haiku to read and Sonnet to change |
| `STACKRUDDER_ADVISOR` | Model of Claude's advisor, such as `opus`; none by default |
| `STACKRUDDER_MCP` | MCP servers that Claude always loads, separated by commas; `all` loads every one |
| `STACKRUDDER_MCP_WRITE` | MCP servers whose changes run without asking each time, separated by commas |
| `STACKRUDDER_REVIEW_EFFORT` | Reasoning effort of the reviewer; chosen for each change by default, and `medium` in Codex |
| `STACKRUDDER_WORKER_EFFORT` | Reasoning effort of the worker, in Claude and in Codex, such as `low`, `medium`, `high`, `xhigh` or `max`; the model's default unless set. In Claude a `CLAUDE_CODE_SUBAGENT_EFFORT` of your own wins |
| `STACKRUDDER_OTHER_EFFORT` | Reasoning effort of the other client when it works through `stackrudder worker`; the model's default unless set |
| `STACKRUDDER_HELPER_EFFORT` | Reasoning effort of the helper behind `stackrudder mcp`; the model's default unless set |
| `STACKRUDDER_FAST` | `on` runs the reviewers, `stackrudder worker` and the MCP helper in fast mode, faster and at a higher price; off by default. The session itself runs as you set it in Claude Code (`/fast`) or Codex (`service_tier`). Claude Code offers fast mode only on some models, so a fast Claude reviewer may run on an older Opus |
| `STACKRUDDER_RISK_PATHS` | More paths whose change is risky, such as `src/billing/**,*.proto` |
| `STACKRUDDER_IGNORE_PATHS` | Paths whose change never counts for the check, such as `docs/**,**/fixtures/*.json,*.snap` |
| `STACKRUDDER_SECTIONS_OFF` | Sections of StackRudder's base instructions that sessions leave out, by heading, separated by commas: `authority`, `changes`, `delegation`, `risk and review`, `memory`, `long work`; none by default. Without `risk and review` only the changed paths make a change risky |
| `STACKRUDDER_SKILLS_OFF` | Your own skills, from Claude's `skills` folder, that Claude sessions do not load, separated by commas; none by default |
| `STACKRUDDER_WORK_DAYS` | Days that ended tracked work is kept as a backup; 30 by default |
| `STACKRUDDER_SESSION_DAYS` | Days that the state of an idle session is kept; 7 by default |
| `STACKRUDDER_REVIEW_MINUTES` | Longest a final check may run, from 1 to 60 minutes; 20 by default, 40 for a Claude reviewer of a risky or large change, 60 in an Orca worker |
| `STACKRUDDER_HOME` | Directory for the records instead of `~/.stackrudder` |

All but `STACKRUDDER_HOME` can also live in `~/.stackrudder/settings.json`, which the
settings screen of `stackrudder` edits; there `p` switches to the values of the current project,
which win over the ones for all projects, and a value the session could not use is refused. A session uses the file for each variable that is not
set, so programs started outside a shell, such as Orca from the Dock, get them too.
`stackrudder set --project NAME VALUE` keeps a value for the current checkout only, in
`~/.stackrudder/projects.json`, and comes before the general one; `stackrudder set` shows
each value and where it comes from. Project values are never read from the repository,
so a cloned project cannot turn the check off. A file whose only change is trailing
spaces, line endings or blank lines does not count; a change of indentation does.
