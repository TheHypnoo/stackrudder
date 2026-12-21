package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"

	"github.com/TheHypnoo/stackrudder/internal/bench"
)

func runBench(args []string, in io.Reader, out, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 1 && args[0] == "report":
		err = bench.Report(in, out)
	case len(args) >= 8 && args[0] == "run" && args[1] == "--live":
		c := bench.Config{Dir: args[2], GentleFile: args[3], Model: args[4], Effort: args[5], Tasks: args[8:]}
		if len(c.Tasks) >= 2 && c.Tasks[0] == "--tasks" {
			c.TaskDir, c.Tasks = c.Tasks[1], c.Tasks[2:]
		}
		if len(c.Tasks) >= 2 && c.Tasks[0] == "--arm" {
			c.Arm, c.Tasks = c.Tasks[1], c.Tasks[2:]
		}
		if c.Repeats, err = strconv.Atoi(args[6]); err != nil {
			break
		}
		if c.RunCapUSD, err = strconv.ParseFloat(args[7], 64); err != nil {
			break
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = bench.Run(ctx, c, out)
	default:
		err = fmt.Errorf("expected report or run --live DIR GENTLE_FILE MODEL EFFORT REPEATS CAP_USD [--tasks DIR] [--arm ARM[,ARM...]] [TASK...]")
	}
	if err != nil {
		fmt.Fprintln(stderr, "bench:", err)
		return 1
	}
	return 0
}
