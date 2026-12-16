package claude_test

import (
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/adapters/claude"
)

func TestFinalUsageOnly(t *testing.T) {
	raw := `{"type":"system","subtype":"init","model":"not-evidence"}
{"type":"assistant","message":{"model":"test-a","usage":{"input_tokens":999},"content":[{"type":"tool_use","id":"one","name":"Read"}]}}
{"type":"assistant","message":{"model":"test-a","content":[{"type":"tool_use","id":"one","name":"Read"}]}}
{"type":"result","subtype":"success","is_error":false,"duration_ms":900,"usage":{"input_tokens":30,"cache_creation_input_tokens":10,"cache_read_input_tokens":60,"output_tokens":20}}`
	o, err := claude.Observe(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if o.Model != "test-a" || *o.UncachedInput != 40 || *o.CachedInput != 60 || *o.Output != 20 || *o.ToolCalls != 1 || *o.ElapsedMS != 900 || o.Reasoning != nil {
		t.Fatal(o)
	}
}

func TestRejectsAmbiguousOrFailedCaptures(t *testing.T) {
	result := `{"type":"result","subtype":"success","is_error":false}`
	for _, raw := range []string{"", result + "\n" + result, strings.Replace(result, "false", "true", 1), `{"type":"assistant","message":{"model":"a"}}
{"type":"assistant","message":{"model":"b"}}
` + result, `{"type":"result","subtype":"success","is_error":false,"usage":{"input_tokens":4294967295,"cache_creation_input_tokens":1}}`} {
		if _, err := claude.Observe(strings.NewReader(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	o, err := claude.Observe(strings.NewReader(result))
	if err != nil || o.Model != "" || o.UncachedInput != nil || o.Output != nil {
		t.Fatal(o, err)
	}
}

func TestModelBreakdownCannotHideMixedUsage(t *testing.T) {
	raw := `{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m1":{},"m2":{}}}`
	if _, err := claude.Observe(strings.NewReader(raw)); err == nil {
		t.Fatal("mixed models accepted")
	}
}
