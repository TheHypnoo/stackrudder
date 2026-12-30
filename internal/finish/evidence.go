package finish

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

type runResult uint8

const (
	runUnknown runResult = iota // missing, denied or unable to start
	runPassed
	runFailed
)

type toolRun struct {
	command, output string
	result          runResult
}

// A script's exit status belongs to the whole script, not necessarily
// to the test. Require the same standalone command for defects and fixes.
func lastRun(runs []toolRun, command string) toolRun {
	command = strings.TrimSpace(command)
	if command == "" || strings.ContainsAny(command, ";&|<>\r\n`") || strings.Contains(command, "$(") {
		return toolRun{}
	}
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].command == command {
			return runs[i]
		}
		if work.Ends(runs[i].command, command) {
			break // a later, ambiguous attempt invalidates earlier evidence
		}
	}
	return toolRun{}
}

// readReview accepts a defect only when the stream shows the named command failing.
func readReview(stream []byte, project, original string) (verdict, float64, error) {
	var (
		v        *verdict
		cost     float64
		commands = map[string]string{} // tool call to command
		tools    = map[string]bool{}
		runs     []toolRun
		looked   bool
	)
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		var e struct {
			Type    string
			Cost    float64  `json:"total_cost_usd"`
			Verdict *verdict `json:"structured_output"`
			Message json.RawMessage
		}
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return verdict{}, cost, fmt.Errorf("invalid stream: %w", err)
		}
		if e.Type == "result" {
			v, cost = e.Verdict, e.Cost
			continue
		}
		var message struct {
			Content []struct {
				Type, Name, ID string
				Input          struct{ Command string }
				Call           string `json:"tool_use_id"`
				Error          *bool  `json:"is_error"`
				Content        json.RawMessage
			}
		}
		if json.Unmarshal(e.Message, &message) != nil {
			continue // some events carry plain text
		}
		for _, item := range message.Content {
			switch item.Type {
			case "tool_use":
				tools[item.ID] = true
				if item.Name == "Bash" {
					commands[item.ID] = strings.TrimSpace(item.Input.Command)
				}
			case "tool_result":
				looked = looked || tools[item.Call] && (item.Error == nil || !*item.Error)
				command, ok := commands[item.Call]
				if !ok {
					continue
				}
				text := plain(item.Content)
				runs = append(runs, toolRun{command, text, claudeResult(command, item.Error, text)})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return verdict{}, cost, err
	}
	if v == nil {
		return verdict{}, cost, errors.New("the reviewer gave no verdict")
	}
	v.ran, v.looked = runs, looked
	return v.proven(runs, project, original), cost, nil
}

var exitCode = regexp.MustCompile(`Exit code (\d+)`)

func claudeResult(command string, failed *bool, output string) runResult {
	if failed == nil {
		return runUnknown
	}
	if !*failed {
		return runPassed
	}
	if m := exitCode.FindStringSubmatch(output); m != nil {
		if code, err := strconv.Atoi(m[1]); err == nil && code != 0 {
			return exitResult(command, output, &code)
		}
	}
	return runUnknown
}

// readCodexReview is readReview for the events of codex exec, which report no cost.
func readCodexReview(stream []byte, project, original string) (verdict, float64, error) {
	var (
		runs   []toolRun
		answer string
		tokens int
		looked bool
	)
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		var e struct {
			Type  string
			Usage struct {
				Input  int `json:"input_tokens"`
				Output int `json:"output_tokens"`
			}
			Item struct {
				Type, Text, Command string
				Output              string `json:"aggregated_output"`
				Code                *int   `json:"exit_code"`
			}
		}
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return verdict{}, 0, fmt.Errorf("invalid stream: %w", err)
		}
		tokens += e.Usage.Input + e.Usage.Output // only turn.completed carries it
		if e.Type != "item.completed" {
			continue
		}
		switch e.Item.Type {
		case "agent_message":
			answer = e.Item.Text
		case "command_execution":
			command := shellScript(e.Item.Command)
			result := exitResult(command, e.Item.Output, e.Item.Code)
			if result == runFailed && powerShell.MatchString(e.Item.Command) && startedNothing(e.Item.Output) {
				result = runUnknown
			}
			runs = append(runs, toolRun{command, e.Item.Output, result})
			looked = looked || e.Item.Code != nil && *e.Item.Code == 0
		}
	}
	if err := scanner.Err(); err != nil {
		return verdict{}, 0, err
	}
	var v verdict
	if err := json.Unmarshal([]byte(answer), &v); err != nil || v.Verdict == "" {
		return verdict{tokens: tokens}, 0, errors.New("the reviewer gave no verdict")
	}
	v.ran, v.tokens, v.looked = runs, tokens, looked
	return v.proven(runs, project, original), 0, nil
}

// powerShell starts a command such as: "C:\\dir\\powershell.exe" -Command 'go test .'
var powerShell = regexp.MustCompile(`^("[^"\n]*[\\/](?i:powershell|pwsh)\.exe"|(?:[^\s"';&|]*[\\/])?(?i:powershell|pwsh)(?:\.exe)?) -Command `)

var (
	colors       = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	notStarted   = regexp.MustCompile(`\+ FullyQualifiedErrorId : (CommandNotFoundException|UnauthorizedAccess|NativeCommandFailed)$`)
	notStarted7  = regexp.MustCompile(`is not recognized as a name of a cmdlet, function, script file, or executable program\. Check the spelling of the name, or if a path was included, verify that the path is correct and try again\.$`)
	notAProgram7 = regexp.MustCompile(`^ResourceUnavailable: Program '[^']*' failed to run: `)
)

// startedNothing reports whether PowerShell could not start the command: its exit code is
// then 1, as for a failed test. Version 5 translates the message but not the error's name.
func startedNothing(output string) bool {
	text := strings.Join(strings.Fields(colors.ReplaceAllString(output, "")), " ") // it wraps lines
	return notStarted.MatchString(text) || notStarted7.MatchString(text) || notAProgram7.MatchString(text)
}

// shellScript returns the script in a command such as: /bin/zsh -lc 'go test .'
func shellScript(command string) string {
	shell, word, ok := strings.Cut(command, " -lc ")
	if start := powerShell.FindString(command); start != "" {
		word = command[len(start):]
	} else if !ok || strings.ContainsAny(shell, " \t\n;&|") || !slices.Contains([]string{"bash", "sh", "zsh"}, filepath.Base(shell)) {
		return command
	}
	var script strings.Builder
	var quote byte
	for i := 0; i < len(word); i++ {
		c := word[i]
		switch {
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && i+1 < len(word) && (quote == 0 || quote == '"' && strings.IndexByte("\"\\$`", word[i+1]) >= 0):
			i++
			script.WriteByte(word[i])
		default:
			script.WriteByte(c)
		}
	}
	return strings.TrimSpace(script.String())
}

// proven keeps a defect only when its command was seen failing and its test is there.
func (v verdict) proven(runs []toolRun, project, original string) verdict {
	if v.Verdict != "defect" {
		return v
	}
	run := lastRun(runs, v.Command)
	if run.result != runFailed || !filepath.IsLocal(v.File) || !strings.Contains(filepath.Base(v.File), "stackrudder_proof") {
		v.Verdict = "unproven"
		return v
	}
	body, err := os.ReadFile(filepath.Join(project, v.File))
	if _, exists := os.Lstat(filepath.Join(original, v.File)); err != nil || exists == nil || len(body) > 20_000 {
		v.Verdict = "unproven"
		return v
	}
	v.test, v.output = string(body), run.output
	return v
}

// plain reads a tool result, which is a string or a list of text blocks.
func plain(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []struct{ Text string }
	_ = json.Unmarshal(raw, &blocks) // any other shape counts as no text
	for _, b := range blocks {
		text += b.Text
	}
	return text
}
