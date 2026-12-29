package main

import (
	"fmt"
	"io"
	"os"

	"github.com/TheHypnoo/stackrudder/internal/finish"
)

// runWorker hands a decided change to the other client in the current folder.
func runWorker(task string, out, stderr io.Writer) int {
	dir, err := os.Getwd()
	report := ""
	if err == nil {
		report, err = finish.Delegate(dir, task)
	}
	if report != "" {
		fmt.Fprintln(out, report)
	}
	if err != nil {
		fmt.Fprintln(stderr, "worker:", err)
		return 1
	}
	return 0
}
