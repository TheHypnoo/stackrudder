package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/TheHypnoo/stackrudder/internal/budget"
	"github.com/TheHypnoo/stackrudder/internal/history"
)

func sessionCommand(args []string, out io.Writer) error {
	switch {
	case len(args) == 4 && args[1] == "init-db", len(args) == 3 && args[1] == "history":
		if args[1] == "init-db" {
			limit, err := strconv.Atoi(args[3])
			if err != nil {
				return fmt.Errorf("expected an integer limit")
			}
			if err := history.Create(args[2], limit); err != nil {
				return err
			}
		}
		h, err := (history.Store{Dir: args[2]}).Read()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(h)
	case len(args) == 4 && args[1] == "init":
		limit, err := strconv.Atoi(args[3])
		if err != nil {
			return fmt.Errorf("expected an integer limit")
		}
		if err := budget.Create(args[2], limit); err != nil {
			return err
		}
	case len(args) == 3 && args[1] == "status":
	default:
		return fmt.Errorf("expected init DIR LIMIT, status DIR, init-db DIR LIMIT or history DIR")
	}
	s, err := budget.Read(args[2])
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(s)
}
