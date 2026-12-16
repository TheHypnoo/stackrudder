package codex_test

import (
	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"strings"
	"testing"
)

func TestOneCompletedTurn(t *testing.T) {
	stream := `{"type":"thread.started","thread_id":"private"}
{"type":"turn.started"}
{"type":"item.completed","item":{"text":"private"}}
{"type":"turn.completed","usage":{"input_tokens":120,"cached_input_tokens":90,"output_tokens":30,"reasoning_output_tokens":7}}`
	m, err := (codex.Terminal{}).ReadTurn(strings.NewReader(stream))
	if err != nil || *m.CachedInput != 90 || *m.UncachedInput != 30 || *m.Output != 30 || *m.Reasoning != 7 {
		t.Fatalf("%+v %v", m, err)
	}
	for _, bad := range []string{stream + "\n" + stream, strings.Replace(stream, "90", "121", 1), `{"type":"turn.failed"}`, `{"type":"turn.started"}`, `{"type":"turn.completed"}`} {
		if _, err := (codex.Terminal{}).ReadTurn(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestObserveDistinctCallsAndSpawnedThreads(t *testing.T) {
	stream := `{"type":"turn.started"}
{"type":"item.started","item":{"type":"command_execution","id":"a"}}
{"type":"item.completed","item":{"type":"command_execution","id":"a"}}
{"type":"item.completed","item":{"type":"command_execution","id":"a"}}
{"type":"item.completed","item":{"type":"collab_tool_call","id":"b","tool":"spawn_agent","status":"completed","receiver_thread_ids":["x","x","y"]}}
{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}
{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":4,"output_tokens":5}}`
	o, err := codex.Observe(strings.NewReader(stream))
	if err != nil || o.Message != "answer" || o.ToolCalls == nil || *o.ToolCalls != 2 || o.Workers == nil || *o.Workers != 2 || *o.UncachedInput != 6 {
		t.Fatalf("%+v %v", o, err)
	}
}
