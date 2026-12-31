package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
)

// runAccept keeps the problems that the user decided to leave, which reviews of this project
// then do not raise again.
func runAccept(args []string, out, stderr io.Writer) int {
	err := func() error {
		home, err := stackrudderHome()
		if err != nil {
			return err
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		switch {
		case len(args) == 2 && args[0] == "--forget":
			n, err := strconv.Atoi(args[1])
			if err != nil {
				return errors.New("a number of the list is required")
			}
			a, err := finish.Forget(home, dir, n)
			if err == nil {
				fmt.Fprintln(out, "Reviews may raise it again:", a.What)
			}
			return err
		case len(args) == 1 && !strings.HasPrefix(args[0], "-"):
			if err := finish.Accept(home, dir, args[0]); err != nil {
				return err
			}
			fmt.Fprintln(out, "Reviews of this project will not raise it again. See or undo it with: stackrudder accept")
			return nil
		case len(args) > 0:
			return errors.New("usage: stackrudder accept ['PROBLEM AND WHY IT STAYS' | --forget N]")
		}
		all, err := finish.AllAccepted(home, dir)
		if err != nil {
			return err
		}
		if len(all) == 0 {
			fmt.Fprintln(out, "Nothing accepted in this project.")
			return nil
		}
		for i, a := range all {
			fmt.Fprintf(out, "%d. %s (%s)\n", i+1, a.What, a.At.Local().Format("Jan 2 2006"))
		}
		fmt.Fprintln(out, "Undo with: stackrudder accept --forget N")
		return nil
	}()
	if err != nil {
		fmt.Fprintln(stderr, "accept:", err)
		return 1
	}
	return 0
}
