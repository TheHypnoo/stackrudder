# How checks work

A task check answers **“Did this command pass?”** An independent review asks
**“What could the tests have missed?”** Neither replaces your CI suite.

## Tracked work

The agent records tasks and a check for the whole request. For each task
with a command, StackRudder requires a pass on the current Git snapshot
before closing it. If no command can prove the result, the agent must
explain the manual check.

Claude Code reports successful foreground commands through a hook. In
Codex, `work done` and `work check` run the commands in the client's
sandbox. The full check must pass on the final snapshot.

Use separate worktrees for simultaneous edits. Two sessions in one checkout
can see each other's changes. A recent edit by another session triggers a
warning at startup.

## Independent review

In a Git checkout, finishing tracked code changes, reporting `Risk: high`
or changing sensitive paths such as migrations, authentication or CI can
trigger a review. Documentation-only changes normally don't. Without a review,
the agent may get one reminder about a missing test or a UI it hasn't inspected.

By default the agent asks before spending quota. `stackrudder review` records
approval for the next stop; `--session` extends it to later risky changes.
Orca workers started by a coordinator can run checks without asking.

**Still working?** Ask for a review in the session that owns the plan.
If six of seven tasks are done, even an approval in a new turn checks
the changes since the plan started. The reviewer sees what remains open.
The partial review neither closes tasks nor replaces the final check.

Run `stackrudder review status` **inside that session** to inspect progress
without requesting or paying for another review. `requested` waits for the
agent to stop; `preparing` builds the review; `running` means a reviewer
process started. The latest result includes a timestamp. A skipped,
interrupted or failed review isn't a pass. The hook asks the agent to
report the outcome even if there are no defects.

The reviewer reads your request and diff in a separate project copy. It can
run a test to demonstrate a defect. The agent decides whether that test
matches your request. Up to three maintenance notes can accompany the result;
they don't reject a change.

A design problem often can't be shown by one test. The reviewer can raise
one as a **design decision**, if it names the files, a concrete case in which
the design fails and the cost of changing it. If a file doesn't exist or the
case is missing, it stays a note. A decision doesn't reject the change: the
agent is told to explain it and ask you, not to fix or drop it. When two
clients review, each can raise one.

| Outcome | Meaning |
| --- | --- |
| `pass` | No demonstrated defect. The reviewer may have inspected code without running a test. |
| `defect` | StackRudder found the new proof file and observed its standalone command fail. |
| `fixed` | The rerun succeeded and showed positive test evidence. |
| `not fixed` / `left as is` | The test failed again, or no relevant fix was attempted. |
| `unproven` / `unverified` / `error` | Evidence was insufficient or the check couldn't finish. |

For pytest, a defect requires exit 1 and a reported test failure. A
[selection with no tests](https://docs.pytest.org/en/stable/reference/exit-codes.html)
is inconclusive, not a defect.

A zero exit status alone cannot confirm a fix. StackRudder looks for passed
tests in the output of pytest, unittest, Vitest, Jest, Mocha, Bun, Cargo, Node
(TAP or spec) and `go test -v`. Skips or unfamiliar summaries can leave a fix
unconfirmed. **Confirming one fix is not another full review.**

A test that fails again counts as `unverified`, not `not fixed`, when it may
not have tried the fix: its command sets a program that was built before the
defect was found, such as `APP=target/app`, or the checkout moved to a branch
without that commit.

Use `stackrudder checked HEAD` to query the latest local result matching the
commit's Git tree. Exit 0 requires a non-partial `pass` or `fixed`; 1 means
a partial check, no match, another
outcome or a read error; 2 means invalid arguments or revision. Uncommitted
edits aren't part of HEAD.

## Problems you decide to leave

When you tell the agent to leave a real defect or design decision, it can keep
your choice with `stackrudder accept 'the problem and why it stays'`. Later
reviews of that project, in any of its worktrees, are told not to raise it
again unless a change makes it worse. `stackrudder accept` lists them and
`--forget N` removes one. The list is local and isn't shared with your team.

## Review a pull request

`stackrudder review 123` reviews a GitHub pull request, including one from
somebody else, and prints the result with the failing test. It needs `gh`.
The code goes to a temporary clone: your checkout and branches don't change
and nothing is published. The command exits with 0 only for a `pass`.

The pull request's own hooks, client settings and instructions aren't loaded,
and its tests run in the client's sandbox. On macOS and Linux its commands
can't read your home directory, except for toolchains and package caches. They
can't reach the network or services on your machine, so tests that start a local
server may fail. They see only basic environment variables such as `PATH`.
On Windows use Codex, because Claude has no sandbox there; its commands can
still read your files. So on Windows StackRudder refuses a pull request by
somebody else unless you add `--trust`: `stackrudder review 123 --trust`.
Dependencies that Git ignores, such as `node_modules`,
aren't in the clone: without them the reviewer may only be able to read.

## What stays on disk

StackRudder keeps requests, task records and snapshots under
`~/.stackrudder/work` and session state and review logs under
`~/.stackrudder/checks`. Treat these as sensitive. The checkout can show an
ignored `.stackrudder/work.md` preview when safe. If unavailable, use
`stackrudder work show`. Edited or pre-existing previews are left alone.
After upgrading, an old preview may remain because older versions didn't
record its fingerprint. Compare it with `stackrudder work show` and move
it outside the checkout if you want StackRudder to create a fresh preview
on the next update. Keep any personal notes.

A snapshot is not the review copy: the copy can include ignored files and
dependencies. Ignore patterns are not access controls. Reviews still use
your configured clients and their providers.

See [reviewers, timeouts and retention](settings.md).
