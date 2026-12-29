package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	// Under the name of a client, through a link, this program is that client for programs
	// that run it by name.
	if name := filepath.Base(os.Args[0]); adapters.Has(name) {
		os.Exit(run(append([]string{name}, os.Args[1:]...), os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) == 1 && interactive() {
		os.Exit(runUI())
	}
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	name, rest := args[0], args[1:]
	if adapters.Has(name) {
		fmt.Fprintf(stderr, "%s: %v\n", name, start(name, rest)) // returns only on failure
		return 1
	}
	switch name {
	case "install", "uninstall":
		return runInstall(args, out, stderr)
	case "work":
		return runWork(rest, out, stderr)
	case "set":
		return runSet(rest, out, stderr)
	case "usage":
		return runUsage(rest, out, stderr)
	case "checked":
		return runChecked(rest, out, stderr)
	case "doctor":
		if len(rest) == 0 {
			return runDoctor(out)
		}
	case "review":
		if len(rest) == 0 || len(rest) == 1 && rest[0] == "--session" {
			return runReview(len(rest) == 1, out, stderr)
		}
	case "hook":
		if len(rest) == 1 {
			return runHook(rest[0], in, out, stderr)
		}
	case "status":
		if len(rest) == 0 {
			return runStatus(in, out)
		}
	case "worker":
		if len(rest) == 1 {
			return runWorker(rest[0], out, stderr)
		}
	case "mcp":
		if len(rest) == 2 {
			return askServer(rest[0], rest[1], false, out, stderr)
		}
		if len(rest) == 3 && rest[0] == "--write" {
			return askServer(rest[1], rest[2], true, out, stderr)
		}
	case "help", "--help", "-h":
		if len(rest) == 0 {
			fmt.Fprintln(out, usage)
			fmt.Fprintln(out, "Clients:", strings.Join(adapters.Names(), ", "))
			return 0
		}
		if name == "help" && len(rest) == 1 {
			switch rest[0] {
			case "research":
				fmt.Fprintln(out, researchHelp)
				return 0
			case "session":
				fmt.Fprintln(out, sessionHelp)
				return 0
			}
		}
	default:
		return runResearch(args, in, out, stderr)
	}
	fmt.Fprintln(stderr, usage)
	return 2
}
