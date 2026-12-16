package policy

import (
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// ReviewSchema is shared by the provider adapters. Go also checks the
// relationship between verdict and reason, independent of provider support.
const ReviewSchema = `{
 "type":"object","additionalProperties":false,
 "required":["kind","reason","evidence"],
 "properties":{
  "kind":{"type":"string","enum":["pass","defect","insufficient_evidence"]},
  "reason":{"type":"string","enum":["none","test_failure","regression","scope","behavior","tests","context","access"]},
  "evidence":{"type":"string"}
 }
}`

func StructuredVerdict(raw string) Verdict {
	if strings.TrimSpace(raw) == "" {
		return Verdict{Kind: "insufficient_evidence", Reason: "empty"}
	}
	invalid := Verdict{Kind: "invalid_format"}
	if !utf8.ValidString(raw) {
		return invalid
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return invalid
	}
	fields := map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return invalid
		}
		name, ok := key.(string)
		if !ok || (name != "kind" && name != "reason" && name != "evidence") {
			return invalid
		}
		if _, exists := fields[name]; exists {
			return invalid
		}
		token, err := dec.Token()
		value, ok := token.(string)
		if err != nil || !ok || strings.TrimSpace(value) == "" {
			return invalid
		}
		fields[name] = value
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || len(fields) != 3 {
		return invalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return invalid
	}
	kind, reason := fields["kind"], fields["reason"]
	switch kind {
	case "pass":
		if reason == "none" {
			return Verdict{Kind: kind}
		}
	case "defect":
		switch reason {
		case "test_failure", "regression", "scope", "behavior":
			return Verdict{Kind: kind, Reason: reason}
		}
	case "insufficient_evidence":
		switch reason {
		case "tests", "context", "access":
			return Verdict{Kind: kind, Reason: reason}
		}
	}
	return invalid
}
