// Package profiles holds the instructions and settings StackRudder gives each client.
package profiles

import _ "embed"

//go:embed core/CORE.md
var Core string

// Work goes with Core where StackRudder's hooks are active.
//
//go:embed core/WORK.md
var Work string

//go:embed core/settings.json
var ClaudeSettings []byte

//go:embed core/mcp.json
var ClaudeServers []byte

//go:embed core/codex.toml
var CodexConfig []byte
