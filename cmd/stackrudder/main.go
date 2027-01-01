package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	// Under the name of a client, through a link, this program is that client for programs
	// that run it by name.
	if name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe"); adapters.Has(name) {
		os.Exit(run(append([]string{name}, os.Args[1:]...), os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) == 1 && interactive() {
		os.Exit(runUI())
	}
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// The same routes dispatch commands and reserve their names for the CLI.
type invocation struct {
	args        []string
	in          io.Reader
	out, stderr io.Writer
}

func (c invocation) invalid() int {
	fmt.Fprintln(c.stderr, usage)
	return 2
}

func (c invocation) install() int { return runInstall(c.args, c.out, c.stderr) }

var commands = map[string]func(invocation) int{
	"install": invocation.install, "uninstall": invocation.install,
	"work":    func(c invocation) int { return runWork(c.args[1:], c.out, c.stderr) },
	"set":     func(c invocation) int { return runSet(c.args[1:], c.out, c.stderr) },
	"usage":   func(c invocation) int { return runUsage(c.args[1:], c.out, c.stderr) },
	"checked": func(c invocation) int { return runChecked(c.args[1:], c.out, c.stderr) },
	"accept":  func(c invocation) int { return runAccept(c.args[1:], c.out, c.stderr) },
	"update":  func(c invocation) int { return runUpdate(c.args[1:], c.out, c.stderr) },
	"merge":   func(c invocation) int { return runMerge(c.args[1:], c.out, c.stderr) },
	"doctor": func(c invocation) int {
		if len(c.args) != 1 {
			return c.invalid()
		}
		return runDoctor(c.out)
	},
	"review": func(c invocation) int {
		if len(c.args) == 1 {
			return runReview("", c.out, c.stderr)
		}
		if len(c.args) == 2 && (c.args[1] == "--session" || c.args[1] == "status") {
			return runReview(c.args[1], c.out, c.stderr)
		}
		if len(c.args) == 2 && !strings.HasPrefix(c.args[1], "-") {
			return runReviewPull(c.args[1], false, c.out, c.stderr)
		}
		if len(c.args) == 3 && !strings.HasPrefix(c.args[1], "-") && c.args[2] == "--trust" {
			return runReviewPull(c.args[1], true, c.out, c.stderr)
		}
		return c.invalid()
	},
	"hook": func(c invocation) int {
		if len(c.args) != 2 {
			return c.invalid()
		}
		return runHook(c.args[1], c.in, c.out, c.stderr)
	},
	"status": func(c invocation) int {
		if len(c.args) != 1 {
			return c.invalid()
		}
		return runStatus(c.in, c.out)
	},
	"worker": func(c invocation) int {
		if len(c.args) != 2 {
			return c.invalid()
		}
		return runWorker(c.args[1], c.out, c.stderr)
	},
	"mcp": func(c invocation) int {
		if len(c.args) == 3 {
			return askServer(c.args[1], c.args[2], false, c.out, c.stderr)
		}
		if len(c.args) == 4 && c.args[1] == "--write" {
			return askServer(c.args[2], c.args[3], true, c.out, c.stderr)
		}
		return c.invalid()
	},
	"--version": invocation.version,
	"help":      invocation.help, "--help": invocation.help, "-h": invocation.help,
	"bench":    func(c invocation) int { return runBench(c.args[1:], c.in, c.out, c.stderr) },
	"pilot":    invocation.pilot,
	"session":  func(c invocation) int { return c.result(sessionCommand(c.args, c.out)) },
	"check":    offline(1, workflow),
	"route":    offline(0, workflow),
	"observe":  offline(0, workflow),
	"workflow": live(workflow),
	"plan":     offline(0, terminal),
	"collect":  offline(1, terminal),
	"run":      live(terminal),
	"compare":  offline(0, func(_ []string, in io.Reader, out io.Writer) error { return compare(in, out) }),
	"replay":   invocation.replay,
}

func (c invocation) version() int {
	fmt.Fprintln(c.out, "stackrudder", cmp.Or(version, "built from source"))
	return 0
}

func (c invocation) help() int {
	if len(c.args) == 1 {
		fmt.Fprintln(c.out, usage)
		fmt.Fprintln(c.out, "Clients:", strings.Join(adapters.Names(), ", "))
		return 0
	}
	if len(c.args) == 2 && c.args[0] == "help" {
		switch c.args[1] {
		case "research":
			fmt.Fprintln(c.out, researchHelp)
			return 0
		case "session":
			fmt.Fprintln(c.out, sessionHelp)
			return 0
		}
	}
	return c.invalid()
}

func run(args []string, in io.Reader, out, stderr io.Writer) int {
	c := invocation{args, in, out, stderr}
	if len(args) == 0 {
		return c.invalid()
	}
	name := args[0]
	if run := commands[name]; run != nil {
		return run(c)
	}
	if adapters.Has(name) {
		fmt.Fprintf(stderr, "%s: %v\n", name, start(name, args[1:]))
		return 1
	}
	return c.invalid()
}
