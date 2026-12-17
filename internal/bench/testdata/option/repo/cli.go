package todo

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Item is one task.
type Item struct {
	ID    int
	Title string
	Done  bool
}

const usage = "usage: todo list | todo show ID"

// parse splits a command from its operands. Commands take no options.
func parse(args []string) (string, []string, error) {
	if len(args) == 0 {
		return "", nil, fmt.Errorf("%s", usage)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return "", nil, fmt.Errorf("unknown option %s", a)
		}
	}
	return args[0], args[1:], nil
}

// Run executes one command and returns its exit status.
func Run(items []Item, args []string, out, stderr io.Writer) int {
	command, operands, err := parse(args)
	if err == nil {
		switch {
		case command == "list" && len(operands) == 0:
			for _, it := range items {
				printItem(out, it)
			}
			return 0
		case command == "show" && len(operands) == 1:
			id, convErr := strconv.Atoi(operands[0])
			for _, it := range items {
				if convErr == nil && it.ID == id {
					printItem(out, it)
					return 0
				}
			}
			err = fmt.Errorf("no task %s", operands[0])
		default:
			err = fmt.Errorf("%s", usage)
		}
	}
	fmt.Fprintln(stderr, "todo:", err)
	return 1
}

func printItem(out io.Writer, it Item) {
	mark := " "
	if it.Done {
		mark = "x"
	}
	fmt.Fprintf(out, "[%s] %d %s\n", mark, it.ID, it.Title)
}
