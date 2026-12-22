// Command notes is a small notes app.
package main

import (
	"fmt"
	"os"

	"example.com/app/cli"
)

func main() {
	if err := cli.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "notes:", err)
		os.Exit(1)
	}
}
