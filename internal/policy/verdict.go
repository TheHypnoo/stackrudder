package policy

import (
	"strings"
	"unicode"
)

// Verdict retains only bounded categories. A defect is the reviewer's
// finding, not independent proof that the supplied evidence is correct.
type Verdict struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
}

const ReviewInstructions = "Independently verify the worker's requirements against the checkout. Return one line only. " +
	"For a verified result return exactly PASS. For a demonstrated defect return DEFECT <code>: <specific observation>, code test_failure, regression, scope or behavior. " +
	"If unable to verify, return INSUFFICIENT <code>: <missing evidence>, code tests, context or access. No other text."

func Diagnose(reply string) Verdict {
	text := strings.TrimSpace(reply)
	switch text {
	case "PASS":
		return Verdict{Kind: "pass"}
	case "FAIL":
		return Verdict{Kind: "unexplained"}
	case "":
		return Verdict{Kind: "insufficient_evidence", Reason: "empty"}
	}
	invalid := Verdict{Kind: "invalid_format"}
	head, detail, found := strings.Cut(text, ": ")
	if !found || strings.TrimSpace(detail) == "" || strings.IndexFunc(text, unicode.IsControl) >= 0 || strings.ContainsAny(text, "\u2028\u2029") {
		return invalid
	}
	kind, code, _ := strings.Cut(head, " ")
	switch kind {
	case "DEFECT":
		switch code {
		case "test_failure", "regression", "scope", "behavior":
			return Verdict{Kind: "defect", Reason: code}
		}
	case "INSUFFICIENT":
		switch code {
		case "tests", "context", "access":
			return Verdict{Kind: "insufficient_evidence", Reason: code}
		}
	}
	return invalid
}
