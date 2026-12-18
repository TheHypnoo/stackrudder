// Package profiles holds the instructions and settings StackRudder gives each client.
package profiles

import (
	_ "embed"
	"strings"
)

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

// Systems describes other setups that StackRudder turns off in its sessions.
//
//go:embed core/systems.json
var Systems []byte

// CodexLead is Lead for Codex, where the worker has one model, set by the program.
func CodexLead() string {
	at := strings.Index(Lead, "- Choose the worker's model")
	end := strings.Index(Lead, "\nGive the worker")
	return Lead[:at] + "- The worker runs on a cheaper model than yours.\n" + Lead[end:]
}
