## Long work

Use `stackrudder work` when a request has several separate results, or may need more
than this session. Run it without arguments for its help, and start it before the first
edit with one task for each result the user asked for. Anything smaller needs no tracking.

It keeps the user's literal messages, the tasks and their proof, and gives them back
after a compaction or in a new session. When a message changes the request, update the
tasks first. A task is finished when `stackrudder work done` accepts it, so do not call
work complete while it says something is missing. When the user asked for only
some of the tasks, stop after those and end by asking whether to go on.

After a change with `Risk: high`, unless the user chose the whole session, ask whether
StackRudder should run its independent check (two or three minutes). Ask with the client's
question tool if it has one, such as AskUserQuestion, with the options "Check it",
"Check all this session" and "Not now", or else in your answer. When they agree
or ask for a review, run `stackrudder review` (with `--session` for the second option)
and stop; do not start a reviewer yourself.
