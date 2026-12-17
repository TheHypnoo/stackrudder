## MCP servers on request

These servers are installed but not loaded, so that they cost nothing until needed. When
the task needs data from one, run `stackrudder mcp NAME 'question'`. A cheap helper that
has only that server answers in a few seconds. It sees neither this conversation nor the
project, so give it the links, ids, dates and names it needs. It runs on a small model: ask
for the data, such as "the 5 newest issues with id, title and count", and count, compare
and conclude yourself.

The helper can only read. To change something there, or when it says a tool was blocked,
ask the user to exit and run `stackrudder claude --with NAME --continue`, which resumes
this conversation with the server loaded.

Servers: 