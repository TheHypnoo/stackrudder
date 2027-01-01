# Settings

Run `stackrudder set` to see effective values and their sources. In the
terminal interface, open **Settings** and press `p` to switch between all
projects and this checkout. Saved changes apply to new sessions.

```sh
stackrudder set --project STACKRUDDER_RISK_PATHS 'src/billing/**,*.proto'
stackrudder set --project STACKRUDDER_RISK_PATHS ''   # remove that override
```

Priority: **environment → checkout → general → default**. Checkout values
live in `~/.stackrudder/projects.json`, not in the repository. General
values live in `~/.stackrudder/settings.json`. Set `STACKRUDDER_HOME` in
the environment to relocate settings and records.

## Final check

| Setting | Default and alternatives |
| --- | --- |
| `STACKRUDDER_CHECK` | Ask first. `auto`: review risky changes automatically. `always`: every code change. `off`: disable hooks, including reminders and restoring work. |
| `STACKRUDDER_REVIEWER` | Session client; add the other if installed for deep reviews and completed tracked work. Force `claude`, `codex` or `both`. |
| `STACKRUDDER_REVIEW_MODEL` | Override the session client's reviewer model. When only the other client reviews, its own override takes precedence. |
| `STACKRUDDER_REVIEW_EFFORT` | Normally low for Claude, medium for deep changes and Codex. |
| `STACKRUDDER_REVIEW_MINUTES` | 1–60. Defaults: 20 minutes, 40 for a deep Claude review, 60 in an Orca worker. Reviewers silent for 11 minutes stop sooner. |
| `STACKRUDDER_RISK_PATHS` | Extra comma-separated patterns, such as `src/billing/**,*.proto`. |
| `STACKRUDDER_IGNORE_PATHS` | Exclude paths from automatic change detection, e.g. `docs/**,**/fixtures/*.json,*.snap`. Not a privacy filter. |

A sensitive path or more than 400 counted changed lines can make a review
deep. Size alone doesn't trigger a review. With two reviewers, a defect
proved by either sends the change back. Both consume quota. The Codex
reviewer ignores user configuration, so custom providers may not work.

## Models and workers

The main session uses your client's model. Delegation is a recommendation,
not a scheduler. The agent normally keeps small tasks. A worker can take
independent work; asking for the other client uses `stackrudder worker`,
which can edit the **same checkout** for up to 30 minutes.

A full conversation costs little more than a half-empty one; what costs is
reading. So reviews stay in your session unless you ask for workers. Claude is
told once per request when it has read a lot, to search before it opens more.
After a compaction it gets its longest recent answer back word for word, up to
6,000 characters, so a report you are about to act on keeps its details.

| Setting | Effect |
| --- | --- |
| `STACKRUDDER_MODELS` | `best` favors Opus and Astra for auxiliary roles. Explicit role choices take precedence. |
| `STACKRUDDER_WORKER_MODEL` | Default Sonnet in Claude or the newest listed Sol in Codex. `off` disables automatic delegation. |
| `STACKRUDDER_WORKER_EFFORT` | Worker effort; an existing `CLAUDE_CODE_SUBAGENT_EFFORT` wins. |
| `STACKRUDDER_OTHER_MODEL` | Model used by the other client for work or review. |
| `STACKRUDDER_OTHER_EFFORT` | Effort for the cross-client worker. |
| `STACKRUDDER_ADVISOR` | Claude advisor model. Otherwise StackRudder leaves the client's choice alone. |
| `STACKRUDDER_FAST` | `on` requests fast mode for reviewers, cross-client workers and MCP helpers. May cost more. |

Effort defaults to the model's own unless noted. Options such as `low`,
`medium`, `high`, `xhigh` and `max` depend on the client and model.

## Claude MCP servers

Claude sessions defer most MCP servers to reduce startup context. Servers
named in your personal `CLAUDE.md` and plugin servers can stay loaded.
Claude workers can use the servers loaded in the session.

- For repeated use: `stackrudder claude --with sentry`.
- For one question: `stackrudder mcp sentry 'Summarize open issues'`.
  The helper uses plan mode and relies on tools declaring read-only access.
- For a change: `stackrudder mcp --write SERVER 'exact change'`. The Claude
  session asks for approval. Helpers consume quota.

| Setting | Effect |
| --- | --- |
| `STACKRUDDER_MCP` | Always load these comma-separated servers or `all`. |
| `STACKRUDDER_MCP_WRITE` | **Allow writes without `--write`** for these servers. Only list servers you trust. |
| `STACKRUDDER_HELPER_MODEL` | Default Haiku for reads, Sonnet for writes. |
| `STACKRUDDER_HELPER_EFFORT` | Override helper effort. |

## Instructions and records

| Setting | Effect |
| --- | --- |
| `STACKRUDDER_SECTIONS_OFF` | Omit instruction headings: `authority`, `changes`, `delegation`, `risk and review`, `memory`, `long work`. |
| `STACKRUDDER_SKILLS_OFF` | Comma-separated personal Claude skills to disable. |
| `STACKRUDDER_GUARD` | `off` lifts the blocks below. Your own rules still apply. |
| `STACKRUDDER_UPDATE_CHECK` | `off` stops launches from looking for a new release once a day. |
| `STACKRUDDER_WORK_DAYS` | Retain ended work for 30 days by default (1–3650). |
| `STACKRUDDER_SESSION_DAYS` | Retain idle session state for 7 days by default (1–365). Not a limit on all logs. |

## What Claude sessions can't touch

StackRudder blocks reading and editing of `.env`, `.env.local` and the
production, staging and development ones (not `.env.example`), private keys
(`*.pem`, `*.key`), `secrets` folders, `~/.ssh`,
`~/.credentials`, macOS keychains and the AWS and GitHub CLI logins. It also blocks
`git reset --hard`, `git clean`, `git checkout --`, `git stash clear` and
deleting your home directory or the whole disk.

These are Claude Code's own rules. They stop its tools and commands such as
`cat .env`. Without Claude's sandbox, a script can still open those files. With
it, your project's programs can't read them either, so a server that needs
`.env` fails. Codex and OpenCode sessions don't get these blocks.

If a project needs those files, turn the blocks off only there:
`stackrudder set --project STACKRUDDER_GUARD off`. If they are off everywhere, `on`
keeps them in one project. Claude asks you before an agent changes this setting.
The final reviewer and the Claude that `stackrudder worker` starts always keep the blocks.

[How checks work](checks.md) · [Client setup](setup.md)
