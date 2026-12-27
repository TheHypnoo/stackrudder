# Terminal contract

## Plan

Pass one request like [lookup.json](../../examples/terminal/lookup.json) on
stdin. The objective and checks are prompt content, not executable scripts.
Use a unique launch ID and the same controls across benchmark arms.
Model and effort are explicit; the prototype accepts low, medium and high.
It does not check provider availability or choose a fallback.

| Kind | Required safety declaration | Work instruction |
| --- | --- | --- |
| lookup | read-only | Cite evidence without edits. |
| bug | isolated-workspace | Reproduce, fix and verify. |
| feature | isolated-workspace | Implement the bounded change and check acceptance. |

The plan requests direct work without delegation. It does not enforce that
request. The terminal owner must independently isolate the checkout, enforce
permissions, select the native subscription and authorize any live invocation.
Never evaluate the printed arguments as shell text. Planning does not reserve
quota, prove a model was used or establish an isolated benchmark environment.

## Collect

Pair the original request file with one matching, successful
[Codex JSONL stream](https://developers.openai.com/codex/noninteractive/).
The caller is responsible for matching them: a transcript does not attest
the request, environment or client. Keep raw records outside the repository.

Collection expects one turn start and completion. Failed, malformed,
unsupported, incomplete or multiple turns produce no trial. The line limit
is 8 MiB. Item text and thread IDs are discarded. The resulting trial still
contains the supplied launch ID and controls, so use non-sensitive labels.

Cached input is subtracted from total input only when both counters exist.
Reasoning is part of output. The synthetic example yields 90 cached input,
30 uncached input and 30 output tokens, including 7 reasoning tokens.
Missing counters remain unknown. No response model is inferred from usage:
the launch remains unresolved. Acceptance, timing and retries require
independent evidence.

Place the trial alongside matching native and Gentle AI trials in the
[comparison array](evaluation.md). Do not label an unrelated native run
as StackRudder. This workflow tests collection, not the effectiveness of
a live orchestration strategy.

## Live execution

This section describes the single-turn runner. Multi-step runs use the
separate [workflow session format](workflows.md).

Only use trusted input, a trusted Codex executable on PATH and an explicitly
authorized native subscription. Check the active provider and configuration
yourself: the child inherits the local environment. StackRudder does not
inspect credentials, establish a login or verify the billing source.

1. Prepare an isolated Git checkout for each task. Use a real model ID and
   the intended snapshot. The CLI checks for a Git marker, not isolation,
   snapshot identity or the absence of local changes.
2. Create a fresh private session with `stackrudder session init DIR LIMIT`.
   Keep DIR on a local filesystem outside all workspaces. Do not edit or
   remove it while in use. Share that same directory across launches.
3. Only after approval, use `stackrudder run --live DIR WORKSPACE < request.json`
   for a lookup. Edits require `run --live-write DIR WORKSPACE` and a bug
   or feature request. The command requests the corresponding Codex sandbox
   (read-only or workspace-write) and ephemeral mode. It is not a separate
   sandbox. Do not run overlapping edits in a shared checkout.
4. Inspect `stackrudder session status DIR`. The limit counts process attempts,
   not subagents, internal retries, tokens or money. A failed launch, timeout
   or invalid transcript still consumes its reservation. An ID cannot be
   retried in that session. Creation never resets an existing directory.

The CLI passes the prompt via stdin without a shell. It waits up to 15
minutes for Codex, limits buffered output to 32 MiB, and discards child
stderr. Only a successful exit and a valid single turn produce a trial,
including elapsed milliseconds. An error is not proof of zero usage.
The CLI does not run acceptance checks or persist the trial; redirect
stdout to a private file if needed.
