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
func CodexLead() string { return leadWith("- The worker runs on a cheaper model than yours.\n") }

// BestLead is Lead when the user wants only the best models, so the worker runs on the
// session's own one.
func BestLead() string {
	return leadWith("- The worker runs on your own model, so it pays off only for work that does not fit\n  here or for pieces that run at the same time.\n")
}

// leadWith puts bullet in place of the choice of the worker's model and the advice that follows it.
func leadWith(bullet string) string {
	at := strings.Index(Lead, "- Choose the worker's model")
	end := strings.Index(Lead, "\nGive the worker")
	return Lead[:at] + bullet + Lead[end:]
}
