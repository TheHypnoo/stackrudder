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

//go:embed core/LEAD.md
var leadTemplate string

//go:embed core/CLAUDE_MODELS.md
var claudeModels string

// Lead is the standard Claude Code delegation policy.
var Lead = leadWith(claudeModels)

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

func leadWith(guidance string) string {
	return strings.Replace(leadTemplate, "{{worker-model}}\n", guidance, 1)
}
