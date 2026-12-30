package finish

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/system"
)

// runGroup is cmd.Run, but a timeout also ends the commands it started. started runs once the
// program does.
func runGroup(cmd *exec.Cmd, started func()) error { return system.Run(cmd, true, started) }

// named is the copy that install made under this program's own name, next to the ones
// named after the clients.
func named(binary string) string {
	if slices.Contains(Clients, strings.TrimSuffix(strings.ToLower(filepath.Base(binary)), ".exe")) {
		return filepath.Join(filepath.Dir(binary), "stackrudder.exe")
	}
	return binary
}
