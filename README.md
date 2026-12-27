<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo.svg" alt="StackRudder logo: a ship's helm with a check mark at its center" width="128">
  </picture>
</p>

# StackRudder

**An independent reviewer for Claude Code and Codex that proves every defect with a
failing test, and work that survives compaction.**

Coding agents finish with confidence, and some of what they finish is wrong. StackRudder
sits between you and the agent you already use. When a change is risky, a fresh reviewer
that did not write it checks it in a disposable copy of your project, and it can send the
change back only with a test that fails. Your own configuration stays exactly as it is.

```sh
stackrudder claude     # or: stackrudder codex
```

## Why

- **Agents miss their own mistakes.** In 425 real reviews of agent changes, 192 (45%)
  found a defect in work the agent had declared done, each one shown by a failing test.
  When the agent fixed one, the reviewer ran its test again: 87 fixes were confirmed
  that way.
- **Long work gets lost.** Compaction and new sessions forget what you asked. StackRudder
  keeps your literal messages, the tasks and the proof of each one outside the
  conversation, and hands them back.
- **Context costs money.** With about 20 MCP servers, a session started at 51k tokens.
  StackRudder loads servers on request, and the same session starts at 31k.

## What you get

**A final check you can trust.** A fresh reviewer gets your request and the change, in a
throwaway copy of the project. It may send the change back once, and only with a test it
saw failing, so you get proof, not opinions. It is offered when the agent declares
`Risk: high`, when tracked work is complete, and when sensitive paths change, such as
migrations, authentication or CI. By default it asks you first. The median review took two
minutes and cost $0.87.

**Work that survives.** For a request with several results the agent records the tasks and
the command that proves each one. A task closes only when its check passed on the current
code. A compacted or new session picks up from your own words, not from a summary.

**The right model for each piece.** The session keeps the work by default, and hands a piece
to a cheaper worker only when it does not fit in the conversation or splits into several
independent parts. The reviewer is chosen per change: Sonnet at low effort, which found
every one of ten known defects that Opus found, for a third of the cost; or a stronger
model for risky paths and large changes.

**One reminder, never a loop.** A code change with no test, or a UI change nobody looked at
in a browser, gets a single reminder.

**Works with what you have.** Claude Code and Codex, with your plugins, skills, MCP servers,
hooks and permissions. Programs that start the client themselves, such as Orca, t3code or an
Agent SDK app, use StackRudder through a link named after the client. Other systems in your
clients, such as Gentle AI, stay installed and are switched off only inside StackRudder's
sessions.

**Safe by default.** Sessions deny common secret files and the git commands that discard
work. Settings are never read from the repository, so a cloned project cannot turn the check
off. StackRudder's records stay on your machine.

## Install

Requires Go 1.27.5 or later, macOS or Linux, and Claude Code or Codex.

```sh
git clone https://github.com/TheHypnoo/stackrudder.git
cd stackrudder
go install ./cmd/stackrudder      # into $(go env GOPATH)/bin, which must be on your PATH
stackrudder install               # links for programs such as Orca; optional
stackrudder doctor                # checks that everything is in place
```

Then start your client through it, in any Git project:

```sh
stackrudder claude
stackrudder codex
```

Arguments go to the client unchanged. Start `claude` or `codex` as usual to work without
StackRudder. In Codex, accept StackRudder's three hooks once in a terminal: Codex asks only
there.

## See what happened

```sh
stackrudder                # sessions, tracked work, checks with outcome and cost, setup
stackrudder usage 14       # requests, interruptions, working time, cost and checks
stackrudder checked HEAD   # exit 0 only if a check passed on exactly these files
```

`stackrudder checked` lets a merge script or a coordinating agent refuse a change that no
check covered.

## Configure

Every setting has a default, and the check asks before it spends anything. The most used:

| Variable | Effect |
| --- | --- |
| `STACKRUDDER_CHECK` | `auto` checks risky changes without asking, `always` every code change, `off` turns it off |
| `STACKRUDDER_RISK_PATHS` | More paths whose change is risky, such as `src/billing/**` |
| `STACKRUDDER_IGNORE_PATHS` | Paths that never count, such as `docs/**,*.snap` |
| `STACKRUDDER_MCP` | MCP servers that Claude always loads |

Settings can also live in `~/.stackrudder/settings.json`, so programs started outside a shell
get them, and `stackrudder set --project NAME VALUE` keeps a value for one checkout. The
[guide](docs/guide.md) lists every variable and explains each behavior in detail.

## Status

A working prototype in daily use, mostly through Orca with Claude Code and Codex. Tested on
macOS; the test suite also runs on Linux. Windows is not supported. On the newest models the
check does not make the agent solve more tasks: what it adds is catching the defects the
agent would otherwise ship.

## Learn more

- [Guide](docs/guide.md): every behavior and setting
- [Architecture and decisions](docs/architecture.md)
- [Research tools](docs/research/README.md): the offline commands used to measure agents
