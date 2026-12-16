package codex

import (
	"encoding/json"
	"io"

	"github.com/TheHypnoo/stackrudder/internal/replay"
)

type Observation struct {
	replay.Measurements
	Message string `json:"-"`
}

type items struct {
	strictReview                 bool
	calls, threads               map[string]bool
	message                      string
	missingCalls, missingThreads bool
}

func (s *items) record(raw []byte) {
	var e struct {
		Item struct {
			ID, Type, Text, Tool, Status string
			Threads                      []string `json:"receiver_thread_ids"`
		}
	}
	if json.Unmarshal(raw, &e) != nil {
		s.missingCalls = true
		s.missingThreads = true
		return
	}
	i := e.Item
	switch i.Type {
	case "agent_message":
		s.message = i.Text
		return
	case "reasoning", "todo_list", "error", "":
		return
	case "command_execution", "mcp_tool_call", "web_search", "file_change", "dynamic_tool_call":
	case "collab_tool_call":
		if i.Tool == "spawn_agent" && i.Status == "completed" {
			if len(i.Threads) == 0 {
				s.missingThreads = true
			}
			for _, id := range i.Threads {
				if id != "" {
					s.threads[id] = true
				} else {
					s.missingThreads = true
				}
			}
		}
	default:
		s.missingCalls = true
		return
	}
	if i.ID == "" {
		s.missingCalls = true
	} else {
		s.calls[i.ID] = true
	}
}

// Observe counts completed tool items, not starts or model requests.
// A transcript without any tool evidence does not establish a zero count.
func Observe(in io.Reader) (Observation, error) {
	return observe(in, false)
}

func ObserveReview(in io.Reader) (Observation, error) {
	return observe(in, true)
}

func observe(in io.Reader, strict bool) (Observation, error) {
	s := items{calls: map[string]bool{}, threads: map[string]bool{}, strictReview: strict}
	m, err := readTurn(in, &s)
	if err != nil {
		return Observation{}, err
	}
	if n := uint32(len(s.calls)); n > 0 && !s.missingCalls {
		m.ToolCalls = &n
	}
	if n := uint32(len(s.threads)); n > 0 && !s.missingThreads {
		m.Workers = &n
	}
	return Observation{Measurements: m, Message: s.message}, nil
}
