package finish

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Usage is one line of usage.jsonl: how a session has gone so far. Each stop writes the
// session's totals again, so the newest line of a session holds them all.
type Usage struct {
	Session     string    `json:"session"`
	Client      string    `json:"client"`
	Root        string    `json:"root,omitempty"`
	Transcript  string    `json:"transcript,omitempty"`
	Requests    int       `json:"requests"`
	Interrupted int       `json:"interrupted"` // a new request came before the previous one ended
	Seconds     float64   `json:"seconds"`     // the agent's working time, from each request to its stops
	At          time.Time `json:"at"`
	CostUSD     float64   `json:"-"` // read from the transcript when reported, as Claude Code writes it
	Tokens      int       `json:"-"` // instead of a cost, from Codex
}

// account adds the time the agent worked since the request or its last stop, and writes
// the session's totals.
func (e session) account() error {
	s, err := e.load()
	if err != nil || s.At.IsZero() {
		return err
	}
	now := time.Now()
	from := s.At
	if s.Mark.After(from) {
		from = s.Mark
	}
	s.Working += now.Sub(from).Seconds()
	s.Mark = now
	if err := e.save(s); err != nil {
		return err
	}
	client := "claude"
	if codex() {
		client = "codex"
	}
	u := Usage{Session: e.Session, Client: client, Root: e.tree.Root, Transcript: e.Transcript, Requests: s.Requests, Interrupted: s.Interrupted, Seconds: s.Working, At: now}
	f, err := os.OpenFile(filepath.Join(e.logs, "usage.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(u), f.Close())
}

// Usages reads the totals of the sessions active since a time, with what their transcripts
// say they spent.
func Usages(home string, since time.Time) ([]Usage, error) {
	f, err := os.Open(filepath.Join(home, "checks", "usage.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	latest := map[string]int{}
	var all, before []Usage // before holds the totals of earlier stretches of each session
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var u Usage
		if json.Unmarshal(lines.Bytes(), &u) != nil || u.At.Before(since) {
			continue
		}
		i, ok := latest[u.Session]
		if !ok {
			latest[u.Session] = len(all)
			all, before = append(all, u), append(before, Usage{})
			continue
		}
		// Totals that went down mean the session's state was pruned and its counters began again.
		if last := all[i]; u.Requests < last.Requests || u.Requests == last.Requests && u.Seconds < last.Seconds {
			before[i].Requests += last.Requests
			before[i].Interrupted += last.Interrupted
			before[i].Seconds += last.Seconds
		}
		all[i] = u
	}
	for i := range all {
		all[i].Requests += before[i].Requests
		all[i].Interrupted += before[i].Interrupted
		all[i].Seconds += before[i].Seconds
		all[i].CostUSD, all[i].Tokens = spent(all[i].Transcript)
	}
	return all, lines.Err()
}

// spent reads the newest totals in a transcript: the cost that Claude Code writes from time
// to time, subagents included, or the tokens that Codex counts.
func spent(transcript string) (cost float64, tokens int) {
	f, err := os.Open(transcript)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for lines.Scan() {
		b := lines.Bytes()
		if !bytes.Contains(b, []byte(`"cost-state"`)) && !bytes.Contains(b, []byte(`"total_token_usage"`)) {
			continue // most lines are neither, and parsing them all is slow
		}
		var line struct {
			Cost    float64 `json:"totalCostUSD"`
			Payload struct {
				Info struct {
					Total struct {
						Tokens int `json:"total_tokens"`
					} `json:"total_token_usage"`
				} `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &line) != nil {
			continue
		}
		if line.Cost > 0 {
			cost = line.Cost
		}
		if n := line.Payload.Info.Total.Tokens; n > 0 {
			tokens = n
		}
	}
	return cost, tokens
}
