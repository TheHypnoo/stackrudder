package main

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/tui"
)

// runUsage reports how the sessions of the last days went, from StackRudder's own records.
func runUsage(args []string, out, stderr io.Writer) int {
	days := 7
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 1 || len(args) > 1 {
			fmt.Fprintln(stderr, "usage: stackrudder usage [DAYS]")
			return 2
		}
		days = n
	}
	home, err := stackrudderHome()
	if err == nil {
		err = usageReport(home, days, out)
	}
	if err != nil {
		fmt.Fprintln(stderr, "usage:", err)
		return 1
	}
	return 0
}

func usageReport(home string, days int, out io.Writer) error {
	since := time.Now().AddDate(0, 0, -days)
	sessions, err := finish.Usages(home, since)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintf(out, "No StackRudder session in the last %d %s.\n", days, plural(days, "day"))
		return nil
	}
	in := map[string]bool{}
	var requests, interrupted, tokens int
	var seconds, cost float64
	var perSession, costs []float64
	for _, u := range sessions {
		in[u.Session] = true
		requests += u.Requests
		interrupted += u.Interrupted
		seconds += u.Seconds
		perSession = append(perSession, u.Seconds/60)
		tokens += u.Tokens
		if u.CostUSD > 0 {
			cost += u.CostUSD
			costs = append(costs, u.CostUSD)
		}
	}
	fmt.Fprintf(out, "StackRudder in the last %d %s: %d %s, %d %s\n", days, plural(days, "day"), len(sessions), plural(len(sessions), "session"), requests, plural(requests, "request"))
	fmt.Fprintf(out, "Interrupted: %d %s (%.0f%%), when a new request came before the previous one ended\n", interrupted, plural(interrupted, "request"), 100*float64(interrupted)/float64(max(requests, 1)))
	fmt.Fprintf(out, "Agent working time: %.1f min per request, %.0f min per session (median)\n", seconds/60/float64(max(requests, 1)), median(perSession))
	if len(costs) > 0 {
		fmt.Fprintf(out, "Cost: $%.2f in Claude Code at API prices (full sessions), $%.2f per session (median)\n", cost, median(costs))
	}
	if tokens > 0 {
		fmt.Fprintf(out, "Tokens: %d in Codex (full sessions)\n", tokens)
	}
	records, err := tui.Checks(home)
	if err != nil {
		return err
	}
	outcomes := map[string]int{}
	var checks, notes, decisions, undated int
	var checkCost float64
	var times []float64
	for _, r := range records {
		if !in[r.Session] || !r.At.IsZero() && r.At.Before(since) {
			continue
		}
		if r.At.IsZero() {
			undated++
		}
		checks++
		outcomes[r.Outcome]++
		notes += len(r.Notes)
		decisions += len(r.Decisions)
		checkCost += r.CostUSD
		times = append(times, r.Seconds)
	}
	if checks == 0 {
		fmt.Fprintln(out, "Checks: none")
		return nil
	}
	kinds := ""
	for _, k := range []string{"pass", "defect", "fixed", "not fixed", "left as is", "unproven", "unverified", "error"} {
		if outcomes[k] > 0 {
			if kinds != "" {
				kinds += ", "
			}
			kinds += fmt.Sprintf("%d %s", outcomes[k], k)
		}
	}
	fmt.Fprintf(out, "Checks: %d (%s), $%.2f, %.0f s each (median), %d %s, %d design %s\n", checks, kinds, checkCost, median(times), notes, plural(notes, "note"), decisions, plural(decisions, "decision"))
	if undated > 0 {
		fmt.Fprintf(out, "Includes %d undated %s from active sessions.\n", undated, plural(undated, "check"))
	}
	return nil
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(values))
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
