package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
	"github.com/TheHypnoo/stackrudder/internal/settings"
)

// runDoctor prints what the Setup tab shows and what else stops a session from working,
// and fails when something is wrong.
func runDoctor(out io.Writer) int {
	lines := setupStatus()
	home, err := stackrudderHome()
	if err != nil {
		lines = append(lines, "✗ "+err.Error())
	} else {
		if _, err := settings.Load(home); err != nil {
			lines = append(lines, "✗ "+err.Error())
		}
		if _, err := settings.Project(home, "-"); err != nil {
			lines = append(lines, "✗ "+err.Error())
		}
		if _, err := realClient("codex"); err == nil {
			self, err := finish.Self()
			hooks, hookErr := finish.CodexHooks(self)
			switch {
			case err != nil || hookErr != nil:
				lines = append(lines, "✗ cannot tell whether Codex runs the hooks")
			case finish.CodexTrusts(home, hooks):
				lines = append(lines, "✓ Codex runs StackRudder's hooks")
			default:
				lines = append(lines, "✗ Codex has not run StackRudder's hooks: run stackrudder codex in a terminal once and accept them")
			}
			user := os.Getenv("CODEX_HOME")
			if user == "" {
				if dir, err := os.UserHomeDir(); err == nil {
					user = filepath.Join(dir, ".codex")
				}
			}
			if file := launch.ReplacedPrompt(user); file != "" {
				lines = append(lines, "· Codex's config.toml replaces its built-in instructions with "+file+"; remove model_instructions_file unless you want that")
			}
		}
	}
	failed := 0
	for _, line := range lines {
		fmt.Fprintln(out, line)
		if strings.HasPrefix(line, "✗") {
			failed = 1
		}
	}
	return failed
}
