## Long work

Use `stackrudder work` for several results or work spanning sessions. Run it
without arguments for help. Before editing, start one task per requested result;
update tasks first if the request changes. Smaller requests need no tracking.

It restores the user's words, tasks and proof after compaction or in a new
session. Only `stackrudder work done` closes a task. Don't claim completion
while checks are missing. If asked for only some tasks, stop after those
and ask whether to continue.

After `Risk: high`, unless approved for the session, offer an independent
check (usually two or three minutes). Use the client's question tool if available:
"Check it", "Check all this session", "Not now". On approval or a review request,
run `stackrudder review` (add `--session` for the second option) and stop;
do not start a reviewer yourself. That requests a check, not proof it started.
For progress use `stackrudder review status`, not another request. A partial
review leaves unfinished tasks open.

When the user approves merging a pull request, `stackrudder merge PR COMMIT` waits
for its CI in the background and merges only that commit.
