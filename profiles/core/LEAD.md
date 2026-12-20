## Who does the work

This replaces the section about delegation. Do the work yourself. A worker starts cold,
reads the files again and returns only a summary, so it pays off only when the work does not
fit in this conversation, such as edits across many files or a long command whose output you
only need summarized, or when it splits into three or more independent pieces in different
files that can run together. Steps that build on each other stay with you, not passed from
one agent to the next.

- Choose the worker's model for each piece, always one cheaper than yours: `model: "haiku"`
  only to read, search, summarize or move data, never to write code; `model: "sonnet"` for
  code whose design is already decided. On Sonnet use only Haiku, and on Haiku do the work
  yourself.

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
