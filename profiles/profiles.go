// Package profiles holds the instructions and settings StackRudder gives each client.
package profiles

import _ "embed"

//go:embed core/CORE.md
var Core string

// Work goes with Core where StackRudder's hooks are active.
//
//go:embed core/WORK.md
var Work string

// Lead tells an expensive model to direct Worker, which runs on a cheaper one.
//
//go:embed core/LEAD.md
var Lead string

//go:embed core/WORKER.md
var Worker string

// Servers ends with the place for the names of the MCP servers that are not loaded.
//
//go:embed core/SERVERS.md
var Servers string

//go:embed core/settings.json
var ClaudeSettings []byte

//go:embed core/mcp.json
var ClaudeServers []byte

//go:embed core/codex.toml
var CodexConfig []byte
