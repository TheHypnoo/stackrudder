package finish

import (
	"fmt"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

// Session trees and tracked work use separate Git object stores. An approval
// in a later turn must still compare against the original tracked snapshot.
func (e session) trackedChange(w *work.Work) (string, []string, error) {
	now, err := e.work.Tree.Take()
	if err != nil {
		return "", nil, err
	}
	return e.work.Tree.Diff(w.Base, now)
}

func (e session) trackedTurns(w *work.Work) []turn {
	turns := make([]turn, len(w.Messages))
	for i, m := range w.Messages {
		turns[i].User = limit(m, maxText)
	}
	if len(turns) > 0 {
		turns[len(turns)-1].Agent = limit(e.Answer, maxText)
	}
	return turns
}

func (e session) partialReview(s state, w *work.Work, missing []string) (map[string]any, error) {
	s.Done, s.Nudged = true, true // reporting a result must not prompt the agent to finish the plan
	if err := e.save(s); err != nil {
		return nil, err
	}
	change, files, err := e.trackedChange(w)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(counted(files), isCode) {
		return e.skipped("no code changes to review since tracked work began; the work remains open")
	}
	e.partial = fmt.Sprintf("Partial review of work in progress. Review only the changes made so far. Do not reject unfinished tasks for being incomplete. Still pending:\n%s", strings.Join(missing, "\n"))
	answer, _, err := e.check(e.trackedTurns(w), change, false)
	if err == nil {
		answer["systemMessage"] = "StackRudder: partial review (work remains open) · " + strings.TrimPrefix(answer["systemMessage"].(string), "StackRudder: ")
	}
	return answer, err
}
