package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
)

const setUsage = `Usage: stackrudder set                          the values for this checkout and where each comes from
       stackrudder set NAME VALUE               save a value for every project
       stackrudder set --project NAME VALUE     save it for this checkout only
An empty VALUE ('') removes the saved value. A variable in the environment always wins,
then the checkout's value, then the general one.`

func runSet(args []string, out, stderr io.Writer) int {
	if err := set(args, out); err != nil {
		fmt.Fprintln(stderr, "set:", err)
		return 1
	}
	return 0
}

func set(args []string, out io.Writer) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	root, rootErr := "", error(nil)
	if here, err := os.Getwd(); err == nil {
		root, rootErr = snapshot.Root(here)
	}
	project := len(args) > 0 && args[0] == "--project"
	if project {
		args = args[1:]
		if root == "" {
			if errors.Is(rootErr, snapshot.ErrHome) {
				return rootErr
			}
			return fmt.Errorf("not inside a Git checkout")
		}
	}
	switch {
	case len(args) == 2 && project:
		if err := settings.SaveProject(home, root, args[0], args[1]); err != nil {
			return err
		}
	case len(args) == 2:
		values, err := settings.Load(home)
		if err != nil {
			return err
		}
		values[args[0]] = args[1]
		if err := settings.Save(home, values); err != nil {
			return err
		}
	case len(args) != 0 || project:
		return fmt.Errorf("expected NAME VALUE\n%s", setUsage)
	}
	general, err := settings.Load(home)
	if err != nil {
		return err
	}
	own, err := settings.Project(home, root)
	if err != nil {
		return err
	}
	for _, s := range settings.Known {
		value, from := "", "default"
		switch env, set := os.LookupEnv(s.Name); {
		case set:
			value, from = env, "environment"
		case own[s.Name] != "":
			value, from = own[s.Name], "this checkout"
		case general[s.Name] != "":
			value, from = general[s.Name], "general"
		}
		fmt.Fprintf(out, "%-26s %-22s %s\n", s.Name, value, from)
	}
	return nil
}
