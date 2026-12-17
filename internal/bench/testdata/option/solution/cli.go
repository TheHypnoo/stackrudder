package todo

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Item is one task.
type Item struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

const usage = "usage: todo list [--json] | todo show ID"

// parse splits a command from its operands. Only list takes an option.
func parse(args []string) (string, []string, bool, error) {
	if len(args) == 0 {
		return "", nil, false, fmt.Errorf("%s", usage)
	}
	asJSON := false
	var rest []string
	for _, a := range args {
		switch {
		case a == "--json" && args[0] == "list":
			asJSON = true
		case strings.HasPrefix(a, "-"):
			return "", nil, false, fmt.Errorf("unknown option %s", a)
		default:
			rest = append(rest, a)
		}
	}
	return rest[0], rest[1:], asJSON, nil
}

// Run executes one command and returns its exit status.
func Run(items []Item, args []string, out, stderr io.Writer) int {
	command, operands, asJSON, err := parse(args)
	if err == nil {
		switch {
		case command == "list" && len(operands) == 0 && asJSON:
			if err = json.NewEncoder(out).Encode(append([]Item{}, items...)); err == nil {
				return 0
			}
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
