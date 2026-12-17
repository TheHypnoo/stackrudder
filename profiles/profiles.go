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

// CodexLead is Lead for Codex, where the program knows the model and there is one worker.
func CodexLead() string {
	return strings.NewReplacer(
		"This section applies only while you are Opus, Fable or Mythos, and then replaces the one\nabout delegation. You", "This replaces the section about delegation. You",
		"- `worker` with `model: haiku`: nothing is left to decide, as in renames, repeated edits,\n  texts, configuration, or a long command whose output you only need summarized.\n", "",
		"`worker` with its default model: everything else", "The `worker` agent: everything else",
	).Replace(Lead)
}
