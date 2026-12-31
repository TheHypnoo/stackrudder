package finish

import (
	"regexp"
	"slices"
)

// Distinguish tool errors from test failures before either review stage
// interprets the result. In particular, pytest exits 5 for an empty selection.
func exitResult(command, output string, code *int) runResult {
	switch {
	case code == nil || *code < 0 || *code == 126 || *code == 127:
		return runUnknown
	case *code == 0:
		return runPassed
	case pytest.MatchString(command):
		if *code != 1 || !pytestFailure.MatchString(output) {
			return runUnknown
		}
	}
	return runFailed
}

// Exit zero also covers skipped and empty suites. Require a positive result
// in the runner's output. A mixed run is inconclusive: the skipped test could
// be the proof. Leave unrecognized output unverified.
func (r toolRun) confirmsPass() bool {
	output := colors.ReplaceAllString(r.output, "") // a color ends in a letter, next to the count
	if r.result != runPassed || incomplete.MatchString(output) {
		return false
	}
	return slices.ContainsFunc([]*regexp.Regexp{passedCount, passCount, unittestPassed, nodePassed, goPassed},
		func(summary *regexp.Regexp) bool { return summary.MatchString(output) })
}

var (
	pytest        = regexp.MustCompile(`(?:^|[[:space:]/])(?:pytest|py\.test)(?:[[:space:]]|$)`)
	pytestFailure = regexp.MustCompile(`(?m)\b[1-9][0-9]* failed\b|^FAILED [^\n]+::`)

	// Counts of pytest and similar runners, and the lines "Tests" of Vitest and Jest and
	// "test result" of Cargo.
	passedCount = regexp.MustCompile(`(?im)^\s*(?:=+\s*|tests:?\s+|test result: ok\. )?[1-9][0-9]* passed\b`)
	// Bun, Mocha and counters such as pass=1, alone in their line.
	passCount = regexp.MustCompile(`(?m)^\s*(?:[1-9][0-9]* pass|[1-9][0-9]* passing \([^)\n]*\)|pass=[1-9][0-9]*)\s*$`)
	// Python's unittest prints OK alone only when no test was skipped or expected to fail.
	unittestPassed = regexp.MustCompile(`(?m)^Ran [1-9][0-9]* tests? in \S+\s+OK\s*$`)
	// Node TAP and spec reporters print one counter per line.
	nodePassed = regexp.MustCompile(`(?m)^\s*[#ℹ] pass [1-9][0-9]*\s*$`)
	// Go prints PASS for a skipped suite too; only -v shows individual results.
	goPassed = regexp.MustCompile(`(?m)^\s*--- PASS: \S+`)

	incomplete = regexp.MustCompile(`(?im)\b[1-9][0-9]* (skip|skipped|todo|xfailed|xpassed|ignored|pending|failed|errors?)\b|` +
		`^\s*[#ℹ] (skipped|todo|cancelled|fail) [1-9]|# (SKIP|TODO)\b|` +
		`^\s*--- (SKIP|FAIL):|\bno (tests (ran|collected|to run)|test files)\b|\bran 0 tests\b|\b(skip|skipped|todo|pending|ignored|errors?|\w*fail\w*)=[1-9]`)
)
