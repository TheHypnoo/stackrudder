package finish

import "regexp"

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
	if r.result != runPassed || incomplete.MatchString(r.output) {
		return false
	}
	return passedCount.MatchString(r.output) || nodePassed.MatchString(r.output) || goPassed.MatchString(r.output)
}

var (
	pytest        = regexp.MustCompile(`(?:^|[[:space:]/])(?:pytest|py\.test)(?:[[:space:]]|$)`)
	pytestFailure = regexp.MustCompile(`(?m)\b[1-9][0-9]* failed\b|^FAILED [^\n]+::`)

	// Count-first summaries (pytest and similar runners).
	passedCount = regexp.MustCompile(`(?im)^\s*(?:=+\s*)?[1-9][0-9]* passed\b`)
	// Node TAP and spec reporters print one counter per line.
	nodePassed = regexp.MustCompile(`(?m)^\s*[#ℹ] pass [1-9][0-9]*\s*$`)
	// Go prints PASS for a skipped suite too; only -v shows individual results.
	goPassed = regexp.MustCompile(`(?m)^\s*--- PASS: \S+`)

	incomplete = regexp.MustCompile(`(?im)\b[1-9][0-9]* (skipped|xfailed|xpassed|ignored|pending|failed|errors?)\b|` +
		`^\s*[#ℹ] (skipped|todo|cancelled|fail) [1-9]|# (SKIP|TODO)\b|` +
		`^\s*--- (SKIP|FAIL):|\bno (tests (ran|collected|to run)|test files)\b|\bran 0 tests\b|\bskipped=[1-9]`)
)
