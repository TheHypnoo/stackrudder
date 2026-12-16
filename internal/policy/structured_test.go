package policy_test

import (
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"testing"
)

func TestStructuredVerdict(t *testing.T) {
	for _, tc := range []struct{ raw, kind, reason string }{
		{`{"kind":"pass","reason":"none","evidence":"verified rollback"}`, "pass", ""},
		{`{"kind":"defect","reason":"regression","evidence":"balance stays at 3"}`, "defect", "regression"},
		{`{"kind":"insufficient_evidence","reason":"tests","evidence":"no test receipt"}`, "insufficient_evidence", "tests"},
		{"PASS", "invalid_format", ""},
		{`{"kind":"pass","reason":"tests","evidence":"x"}`, "invalid_format", ""},
		{`{"kind":"defect","reason":"tests","evidence":"x"}`, "invalid_format", ""},
		{`{"kind":"pass","reason":"none","evidence":" "}`, "invalid_format", ""},
		{`{"kind":"defect","kind":"pass","reason":"none","evidence":"x"}`, "invalid_format", ""},
		{`{"kind":"pass","reason":"none","evidence":"x","extra":false}`, "invalid_format", ""},
		{`{"kind":"pass","reason":"none","evidence":"x"}PASS`, "invalid_format", ""},
		{`{"kind":"pass","reason":"none","evidence":null}`, "invalid_format", ""},
		{"", "insufficient_evidence", "empty"},
	} {
		if v := policy.StructuredVerdict(tc.raw); v.Kind != tc.kind || v.Reason != tc.reason {
			t.Errorf("%s: %+v", tc.raw, v)
		}
	}
}
