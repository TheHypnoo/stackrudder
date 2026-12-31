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

// decisionAsk follows them when the check left a design decision, which only the user takes.
const decisionAsk = "(For the agent: a design decision above belongs to the user. Do not change code for it and do not drop it, even if you disagree. Once any other work asked for above is done, check its case against the code. Then tell the user the check's result in one or two sentences and put the decision to them in their language: the case in which the design fails, or why you think it does not hold, what changing it costs and what you recommend. If two decisions say the same, join them. End by asking whether to change it or accept it as it is. Only if they accept it, run `stackrudder accept 'the problem and why it stays'`, so that later reviews do not raise it again.)"

const decisionsHeader = "\nDesign decision for the user, which does not block the change:"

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
	text := answer["systemMessage"].(string)
	x, _ := answer[extrasKey].(extras)
	ask := x.ask()
	if ask == "" {
		ask = relayAsk
	}
	answer["reason"] = text + "\n\n" + ask
	return answer
}

// extrasKey holds, inside this program, the extras of a check's answer.
const extrasKey = "extras"

// extras are what a check found besides its verdict.
type extras struct{ decisions, notes []string }

// text is the part of the result with the decisions and the notes.
func (x extras) text() string {
	text := ""
	if len(x.decisions) > 0 {
		text += decisionsHeader + "\n- " + strings.Join(x.decisions, "\n- ")
	}
	if len(x.notes) > 0 {
		text += notesHeader + "\n- " + strings.Join(x.notes, "\n- ")
	}
	return text
}

// ask is what the agent does with them.
func (x extras) ask() string {
	var asks []string
	if len(x.notes) > 0 {
		asks = append(asks, fixNotes)
	}
	if len(x.decisions) > 0 {
		asks = append(asks, decisionAsk)
	}
	return strings.Join(asks, "\n")
}

// headlines count them for the user.
func (x extras) headlines() string {
	text := ""
	if n := len(x.decisions); n > 0 {
		text += fmt.Sprintf("\nStackRudder: %d design %s for you, which the agent will explain", n, plural(n, "decision"))
	}
	if n := len(x.notes); n > 0 {
		text += fmt.Sprintf("\nStackRudder: %d %s on maintainability, for the agent to look at", n, plural(n, "note"))
	}
	return text
}

// AgentFile holds a long message for the agent, so that the box the user sees stays short.
const AgentFile = "for-agent.md"

// forAgent shortens what the user sees of a stop: Claude Code and Orca show the reason,
// which is written for the agent, so a long one moves to AgentFile in the session's folder
// and the reason keeps one line per result and where to read the rest.
func (e session) forAgent(answer map[string]any) (map[string]any, error) {
	if answer == nil {
		return nil, nil
	}
	x, _ := answer[extrasKey].(extras)
	delete(answer, extrasKey)
	reason, ok := answer["reason"].(string)
	text, _ := answer["systemMessage"].(string)
	if !ok || len(reason) <= 400 {
		return answer, nil
	}
	headline := headlines(text)
	file := filepath.Join(e.dir, AgentFile)
	if err := os.WriteFile(file, []byte(reason+"\n"), 0o600); err != nil {
		return nil, err
	}
	if headline == "" {
		first, _, _ := strings.Cut(reason, "\n")
		headline = "StackRudder: " + sentences(first, 200)
	}
	answer["reason"] = headline + x.headlines() + "\n(For the agent: StackRudder's full message is in " + file + ". Read all of it and do what it says.)"
	return answer, nil
}

// headlines keeps of each result its first part, before the details.
func headlines(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "StackRudder: "); ok {
			first, _, _ := strings.Cut(rest, ": ")
			lines = append(lines, "StackRudder: "+strings.TrimSuffix(first, "."))
		} else if strings.HasPrefix(line, "StackRudder ") { // a line of its own, such as a copy left behind
			lines = append(lines, sentences(line, 200))
		}
	}
	return strings.Join(lines, "\n")
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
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
