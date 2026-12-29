- Choose the worker's model for each piece, always one cheaper than yours: `model: "haiku"`
  only to read, search, summarize or move data, never to write code; `model: "sonnet"` for
  code whose design is already decided. On Sonnet use only Haiku, and on Haiku do the work
  yourself.

Data that goes into a tool call, such as rows pasted through an MCP server, is written out
as output, the slowest and costliest part. Move it with a command or an API when one can,
and otherwise hand it to the worker on `haiku` in pieces that run together, checking each
piece as it lands.
