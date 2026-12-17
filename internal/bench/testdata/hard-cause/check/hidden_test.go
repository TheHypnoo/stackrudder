package editor

import (
	"math/rand/v2"
	"testing"
)

// model keeps a full copy of every state, so it cannot share memory by mistake.
type model struct {
	states []string
	done   int
}

func TestHiddenMatchesFullCopies(t *testing.T) {
	words := []string{"", "a", "ñandú", "xyz", "hello world"}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		e, m := New("start"), model{states: []string{"start"}}
		for step := range 60 {
			switch r.IntN(5) {
			case 0, 1, 2:
				at, length, text := r.IntN(12), r.IntN(5), words[r.IntN(len(words))]
				now := []rune(m.states[m.done])
				from := min(at, len(now))
				to := min(from+length, len(now))
				if from == to && text == "" {
					e.Replace(at, length, text)
					break
				}
				next := string(now[:from]) + text + string(now[to:])
				m.states = append(append([]string{}, m.states[:m.done+1]...), next)
				m.done++
				e.Replace(at, length, text)
			case 3:
				if e.Undo() != (m.done > 0) {
					t.Fatalf("seed %d step %d: undo availability", seed, step)
				}
				m.done = max(m.done-1, 0)
			case 4:
				if e.Redo() != (m.done < len(m.states)-1) {
					t.Fatalf("seed %d step %d: redo availability", seed, step)
				}
				m.done = min(m.done+1, len(m.states)-1)
			}
			if e.Text() != m.states[m.done] {
				t.Fatalf("seed %d step %d: text %q, want %q", seed, step, e.Text(), m.states[m.done])
			}
		}
	}
}
