# Your first session

[Install the CLI](../README.md#try-it) first. Use a Git project you trust.
You only need one client.

## Start with a real task

Run `stackrudder claude`, `stackrudder codex` or [`stackrudder opencode`](setup.md#opencode-experimental) from the project. In Codex,
accept the three hooks in an interactive terminal. Then ask for a change as
you normally would. For example, in a project with a job queue:

> Fix the queue limit, add a regression test for a full queue and update
> the API example.

For a request with several results the agent should track each task and
how to verify it. In another terminal in the same checkout, run:

```sh
stackrudder work show
```

If there's no plan, ask the agent to track the work. Single, small requests
normally don't need one. Run `stackrudder work` for the task commands.

## Decide whether to review

When offered a check, choose **Check it** for this change, **Check all this
session** for this and later risky changes, or **Not now** to defer.
The reviewer starts when the agent stops. You can also ask the agent to
review work in progress without closing it. Ask for the status with
`stackrudder review status` rather than requesting a second review.

A failing test goes back to the agent. A passing review means no defect
was demonstrated, not that every test ran. [Read the outcomes](checks.md).

## Merge with one approval

Once you approve merging a pull request, the agent can run
`stackrudder merge PR COMMIT` and finish. StackRudder waits for the CI in the
background, even after the session closes, and merges only that commit. If a
check fails, no check runs or someone pushes again, it doesn't merge. A desktop
notification tells you the result.

`stackrudder merge` lists what waits and `--cancel PR` stops it. Add `--squash`
or `--rebase` for another method. The wait ends after 3 hours or if the
computer restarts. Permission rules you wrote for `gh pr merge` don't cover
this command: add `Bash(stackrudder merge *)` to them.

## Resume or inspect

- **Resume:** start a supported client through StackRudder in the same checkout.
  The agent gets the active plan and knows whether the full check still applies.
- **Browse:** run `stackrudder`. The menu has Tracked work, Final checks,
  Settings and Install. Press Enter to open, Esc to go back and `r` to refresh.
  In first-run setup, `n` continues and Esc skips the rest.
- **Inspect usage:** `stackrudder usage 14` shows recent activity. Omit the
  number for seven days. Costs and tokens from transcripts cover entire
  sessions; older checks without dates are flagged separately. It also shows
  what each reviewer found and cost, for reviews from v0.3.0 on.

[Client setup and troubleshooting](setup.md) · [Settings](settings.md) ·
[Contributing](../CONTRIBUTING.md)
