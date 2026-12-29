package tui

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

// Session is what the records keep of one conversation.
type Session struct {
	ID      string
	Root    string // checkout it works in, empty once it ended or after an idle hour
	Last    time.Time
	Turns   int
	Request string // the latest request
	Working bool   // the latest request has not ended
}

// Sessions reads the session records, newest first.
func Sessions(home string) ([]Session, error) {
	dirs, err := os.ReadDir(filepath.Join(home, "checks"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(home, "checks", d.Name())
		var st struct {
			Turns []struct{ User string }
			At    time.Time
			Done  bool
		}
		info, err := os.Stat(filepath.Join(dir, "state.json"))
		if err != nil {
			continue // a session that never got a request
		}
		if body, err := os.ReadFile(filepath.Join(dir, "state.json")); err != nil || json.Unmarshal(body, &st) != nil {
			continue
		}
		s := Session{ID: d.Name(), Last: info.ModTime(), Turns: len(st.Turns), Working: !st.Done}
		var said []string
		for _, t := range st.Turns {
			said = append(said, t.User)
		}
		s.Request = request(said)
		// Codex reports no end, so an hour without activity counts as one, as for the warning about two sessions.
		if root, err := os.ReadFile(filepath.Join(dir, "root")); err == nil && time.Since(s.Last) < time.Hour {
			s.Root = strings.TrimSpace(string(root))
		}
		all = append(all, s)
	}
	slices.SortFunc(all, func(a, b Session) int { return b.Last.Compare(a.Last) })
	return all, nil
}

// orcaWorker begins the instructions Orca gives a worker; the task itself is not in them.
const orcaWorker = "You are working inside Orca, a multi-agent IDE."

// request is the latest thing the session was asked: for Orca's mail its subject, and past
// a worker's instructions the request before them, or else the worker's task.
func request(turns []string) string {
	worker := ""
	for i := len(turns) - 1; i >= 0; i-- {
		text := turns[i]
		switch {
		case strings.HasPrefix(text, "──── From:"):
			for _, line := range strings.Split(text, "\n") {
				if subject, ok := strings.CutPrefix(line, "Subject: "); ok {
					return "Mail: " + subject
				}
			}
			if _, body, ok := strings.Cut(text, "\n"); ok {
				return "Mail: " + body
			}
		case strings.HasPrefix(text, orcaWorker):
			if worker == "" {
				worker = "Orca worker"
				if _, id, ok := strings.Cut(text, "Your task ID is: "); ok && len(strings.Fields(id)) > 0 {
					worker += ", " + strings.Fields(id)[0]
				}
			}
		default:
			return text
		}
	}
	return worker
}

// Project is the tracked work of one checkout.
type Project struct {
	Name string
	work.Work
}

// Done counts the closed tasks.
func (p Project) Done() int {
	n := 0
	for _, t := range p.Tasks {
		if t.Status == work.Done {
			n++
		}
	}
	return n
}

// Works reads the tracked work of every checkout, the most recently changed first.
func Works(home string) ([]Project, error) {
	files, err := filepath.Glob(filepath.Join(home, "work", "*", "work.json"))
	if err != nil {
		return nil, err
	}
	var all []Project
	for _, f := range files {
		var p Project
		if body, err := os.ReadFile(f); err != nil || json.Unmarshal(body, &p.Work) != nil {
			continue
		}
		name := filepath.Base(filepath.Dir(f))
		if i := strings.LastIndexByte(name, '-'); i > 0 {
			name = name[:i] // the directory ends in a hash of the checkout's path
		}
		p.Name = name
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b Project) int { return b.Touched.Compare(a.Touched) })
	return all, nil
}

// Checks reads the final-check records, newest first.
func Checks(home string) ([]finish.Record, error) {
	f, err := os.Open(filepath.Join(home, "checks", "checks.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var all []finish.Record
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var r finish.Record
		if json.Unmarshal(lines.Bytes(), &r) == nil {
			all = append(all, r)
		}
	}
	slices.Reverse(all)
	return all, lines.Err()
}

// MarkChanged returns the records with Changed set on the newest check of each checkout
// whose code differs since. Reading a large checkout takes seconds, so they run together.
func MarkChanged(records []finish.Record) []finish.Record {
	all := slices.Clone(records)
	var wg sync.WaitGroup
	seen := map[string]bool{}
	for i, r := range all {
		if r.Tree == "" || seen[r.Root] {
			continue
		}
		seen[r.Root] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			if now, err := snapshot.Current(r.Root); err == nil { // a checkout that is gone says nothing
				all[i].Changed = now != r.Tree
			}
		}()
	}
	wg.Wait()
	return all
}
