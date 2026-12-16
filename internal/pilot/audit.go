package pilot

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/adapters/claude"
	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

// Evidence describes the final response, not whether its reasoning is correct.
type Evidence struct {
	Gate         *policy.Verdict     `json:"gate,omitempty"`
	Review       *policy.Verdict     `json:"review,omitempty"`
	Answer       bool                `json:"answer_present"`
	Citations    *bool               `json:"citations_present,omitempty"`
	Measurements replay.Measurements `json:"measurements"`
}

func Audit(task, provider string, in io.Reader) (Evidence, error) {
	var result Evidence
	var text string
	switch provider {
	case "codex":
		o, err := codex.Observe(in)
		if err != nil {
			return result, err
		}
		text, result.Measurements = o.Message, o.Measurements
	case "claude":
		o, err := claude.Observe(in)
		if err != nil {
			return result, err
		}
		text, result.Measurements = o.Message, o.Measurements
	default:
		return result, fmt.Errorf("expected codex or claude")
	}
	result.Answer = strings.TrimSpace(text) != ""
	var cited bool
	switch task {
	case "reviewer":
		v := policy.Diagnose(text)
		result.Review = &v
		return result, nil
	case "lookup":
		cited = cites(text, "queue.go", "Ready", source)
	case "trace":
		cited = cites(text, "ledger.go", "Apply", ledger) && cites(text, "rules.go", "canDebit", rules)
	case "feature", "bug", "batch", "retry":
		return result, nil
	default:
		return Evidence{}, fmt.Errorf("unknown pilot task")
	}
	result.Citations = &cited
	return result, nil
}

// Match file:line or Markdown file#Lline references inside the named fixture function.
func cites(text, file, name, src string) bool {
	if !regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text) {
		return false
	}
	start, end := 0, 0
	for i, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "func ") && strings.Contains(line, " "+name+"(") {
			start = i + 1
		}
		if start > 0 && line == "}" {
			end = i + 1
			break
		}
	}
	re := regexp.MustCompile(`(?:^|[^[:alnum:]_.-])` + regexp.QuoteMeta(file) + `(?::|#L)([0-9]+)\b`)
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil && start > 0 && n >= start && n <= end {
			return true
		}
	}
	return false
}

// AuditReview keeps the reviewer claim separate from the evaluator's decision.
// The caller supplies the test status independently of the untrusted capture.
func AuditReview(provider, tests string, in io.Reader) (Evidence, error) {
	var result Evidence
	if tests != "passed" && tests != "failed" && tests != "missing" {
		return result, fmt.Errorf("expected passed, failed or missing test status")
	}
	var text string
	switch provider {
	case "codex":
		o, err := codex.ObserveReview(in)
		if err != nil {
			return result, err
		}
		text, result.Measurements = o.Message, o.Measurements
	case "claude":
		o, err := claude.ObserveReview(in)
		if err != nil {
			return result, err
		}
		text, result.Measurements = o.Message, o.Measurements
	default:
		return result, fmt.Errorf("expected codex or claude")
	}
	result.Answer = strings.TrimSpace(text) != ""
	v := policy.StructuredVerdict(text)
	if !result.Answer {
		v = policy.Verdict{Kind: "invalid_format"}
	}
	result.Review = &v
	gate := v
	if tests == "failed" {
		gate = policy.Verdict{Kind: "defect", Reason: "test_failure"}
	} else if tests == "missing" && v.Kind == "pass" {
		gate = policy.Verdict{Kind: "insufficient_evidence", Reason: "tests"}
	}
	result.Gate = &gate
	return result, nil
}
