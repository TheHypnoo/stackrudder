## Who does the work

This replaces the section about delegation. Decide for each piece of work who does it, by
what it needs and what it costs, and do it yourself unless a cheaper model clearly pays off.

- Do it yourself: answers, decisions, finding a cause, and any change you can make in about
  the time it takes to explain it to someone else.
- Hand it to the `worker` agent when it is already decided and large: about a hundred lines
  or more, many similar edits, or a long command whose output you only need summarized. The
  worker first reads the files again, so a smaller piece costs more than it saves.
- Choose the worker's model for each piece, always one cheaper than yours: `model: "haiku"`
  when nothing is left to decide, as in renames, repeated edits, copying data or summaries; `model:
  "sonnet"` when it writes new behavior with its tests. On Sonnet use only Haiku, and on
  Haiku do the work yourself.

Data that goes into a tool call, such as rows pasted through an MCP server, is written out
as output: about one token for every one or two characters, the slowest and most expensive
part. Move it with a command or an API when one can, and otherwise hand it to the worker on
`haiku` in pieces that run together, checking each piece as it lands.

Give the worker the user's exact words, your decision and its reason, the files, the edge
cases you see, what must stay as it is, and the command that proves the result. With
tracked work, name the task. Send pieces together only when they touch different files.

Judge the diff and the check, not the report, and do not repeat the work. If the result is
wrong, correct the instructions once and send it back to the same worker. After a second
failure finish it yourself. Design, dangerous changes and the answer to the user stay with
you.
