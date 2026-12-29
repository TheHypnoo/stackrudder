package finish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// reportKey marks, inside this program, a result that the user should hear from the agent.
const reportKey = "report"

func report(answer map[string]any) map[string]any {
	answer[reportKey] = true
	return answer
}

// relayAsk ends the reason of a stop that only has the agent tell the user a check's result.
const relayAsk = "(For the agent: tell the user this result in one or two sentences in their language, with any notes as a short list. Add nothing else and change nothing unless they ask.)"

// fixNotes ends it instead when the check left notes: the user wants those on their change fixed.
const fixNotes = "(For the agent: check each note above that is about this change against the code, fix the ones that hold and run their tests, without asking, and drop a note that does not hold. Then tell the user the result and what you fixed in one or two sentences in their language, with any note you dropped and why, and list the notes marked \"Pre-existing:\" without fixing them.)"

const notesHeader = "\nNotes on maintainability, which do not block the change:"

// told has the agent tell the user a check's result in a short extra turn, because some
// programs, such as Orca, do not show the hook's own message. Claude Code and Orca show
// the reason itself, so it starts with the result.
func told(answer map[string]any) map[string]any {
	if answer == nil || answer[reportKey] == nil {
		return answer
	}
	delete(answer, reportKey)
	if answer["decision"] == "block" {
		return answer
	}
	answer["decision"] = "block"
	ask := relayAsk
	if strings.Contains(answer["systemMessage"].(string), notesHeader) {
		ask = fixNotes
	}
	answer["reason"] = answer["systemMessage"].(string) + "\n\n" + ask
	return answer
}

// agentFile holds a long message for the agent, so that the box the user sees stays short.
const agentFile = "for-agent.md"

// forAgent shortens what the user sees of a stop: Claude Code and Orca show the reason,
// which is written for the agent, so a long one moves to agentFile in the session's folder
// and the reason keeps one line per result and where to read the rest.
func (e session) forAgent(answer map[string]any) (map[string]any, error) {
	if answer == nil {
		return nil, nil
	}
	reason, ok := answer["reason"].(string)
	text, _ := answer["systemMessage"].(string)
	// A defect's reason is the failing test; its notes are only in the message, which the agent does not see.
	if _, notes, found := strings.Cut(text, notesHeader); ok && found && !strings.Contains(reason, notesHeader) {
		reason += "\n\n" + strings.TrimPrefix(notesHeader, "\n") + notes + "\n\n" + fixNotes
		answer["reason"] = reason
	}
	if !ok || len(reason) <= 400 {
		return answer, nil
	}
	headline := headlines(text)
	file := filepath.Join(e.dir, agentFile)
	if err := os.WriteFile(file, []byte(reason+"\n"), 0o600); err != nil {
		return nil, err
	}
	if headline == "" {
		first, _, _ := strings.Cut(reason, "\n")
		headline = "StackRudder: " + sentences(first, 200)
	}
	answer["reason"] = headline + "\n(For the agent: StackRudder's full message is in " + file + ". Read all of it and do what it says.)"
	return answer, nil
}

// headlines keeps of each result its first part, before the details, and counts the notes.
func headlines(text string) string {
	var lines []string
	notes := 0
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "StackRudder: "); ok {
			first, _, _ := strings.Cut(rest, ": ")
			lines = append(lines, "StackRudder: "+strings.TrimSuffix(first, "."))
		} else if strings.HasPrefix(line, "- ") {
			notes++
		} else if strings.HasPrefix(line, "StackRudder ") { // a line of its own, such as a copy left behind
			lines = append(lines, sentences(line, 200))
		}
	}
	if notes > 0 {
		lines = append(lines, fmt.Sprintf("StackRudder: %d notes on maintainability, for the agent to look at", notes))
	}
	return strings.Join(lines, "\n")
}

func note(text string) map[string]any {
	return map[string]any{"systemMessage": "StackRudder: " + text}
}

// sentences shortens s to whole sentences that fit in n bytes, or else cuts it.
func sentences(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if end := strings.LastIndex(s[:n], ". "); end > 0 {
		return s[:end+1]
	}
	return limit(s, n)
}

func limit(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + " [...]"
}
