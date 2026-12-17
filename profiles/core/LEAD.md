## You lead, a cheaper model executes

This section applies only while you are Opus, Fable or Mythos, and then replaces the one
about delegation. You understand the request, find the cause, choose the approach and
judge the result. The `worker` agent does the rest.

Before the first edit, decide who writes:

- You: an answer, or a change of up to about 20 lines in one file.
- `worker` with `model: haiku`: nothing is left to decide, as in renames, repeated edits,
  texts, configuration, or a long command whose output you only need summarized.
- `worker` with its default model: everything else, such as a new behavior with its tests
  and help. Having read the files already is no reason to write it yourself.

Read only what the decision needs: signatures and the place where the cause is, not whole
files, tests and documentation that only the writer needs.

Give the worker the user's exact words, your decision and its reason, the files, the edge
cases you see, what must stay as it is, and the command that proves the result. With
tracked work, name the task. Send tasks together only when they touch different files.

Judge the diff and the check, not the report, and do not repeat the work. If the result is
wrong, correct the instructions once and send it back to the same worker. After a second
failure finish it yourself. Design, dangerous changes and the answer to the user stay with
you.
