package bench

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
	"github.com/TheHypnoo/stackrudder/profiles"
)

// Arms differ only in their instructions and hooks. stackrudder_full adds the worker agent,
// the rule for it and the Opus advisor, which a session gets when the user turns it on.
// stackrudder_unchecked has StackRudder's rules and hooks with the independent check off.
var Arms = append([]string{"native", "gentle_ai"}, stackrudderArms...)

// stackrudderArms run StackRudder's hooks.
var stackrudderArms = []string{"stackrudder", "stackrudder_full", "stackrudder_unchecked"}

func hooked(arm string) bool { return slices.Contains(stackrudderArms, arm) }

// chosen reads a comma-separated list of arms; none means all.
func chosen(list string) ([]string, error) {
	if list == "" {
		return Arms, nil
	}
	arms := strings.Split(list, ",")
	for _, arm := range arms {
		if !slices.Contains(Arms, arm) {
			return nil, fmt.Errorf("unknown arm %q", arm)
		}
	}
	return arms, nil
}

func armText(arm, gentle string) string {
	switch arm {
	case "gentle_ai":
		return gentle
	case "stackrudder", "stackrudder_unchecked":
		return profiles.Core + "\n" + profiles.Work
	case "stackrudder_full":
		return profiles.Core + "\n" + profiles.Work + "\n" + profiles.Lead
	}
	return ""
}

// agents gives the full arm the worker of a session, with the servers every arm loads.
func agents(arm string) ([]string, error) {
	if arm != "stackrudder_full" {
		return nil, nil
	}
	var config struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(profiles.ClaudeServers, &config); err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"worker": launch.Worker(profiles.Worker, "sonnet", slices.Sorted(maps.Keys(config.MCPServers)))})
	return []string{"--agents", string(body)}, err
}

const timeLimit = 15 * time.Minute

// Config describes one live comparison. Every run stops at RunCapUSD.
type Config struct {
	TaskDir                        string // optional; replaces the embedded tasks
	Dir, GentleFile, Model, Effort string
	Repeats                        int
	RunCapUSD                      float64
	Tasks                          []string
	Arm                            string // optional; runs only these arms, separated by commas
}

// Result is one line of results.jsonl. Error means the run itself did not finish.
type Result struct {
	Task      string  `json:"task"`
	Arm       string  `json:"arm"`
	Repeat    int     `json:"repeat"`
	Error     string  `json:"error,omitempty"`
	Grade     Grade   `json:"grade"`
	CostUSD   float64 `json:"cost_usd"`
	Seconds   float64 `json:"seconds"`
	Turns     int     `json:"turns"`
	Tokens    int     `json:"tokens"`
	Subagents int     `json:"subagents"`
	Denials   int     `json:"denials"`
	Models    string  `json:"models"`
	Check     string  `json:"check,omitempty"` // outcome of the final check, whose cost is included
}

var managedBlock = regexp.MustCompile(`(?s)<!-- gentle-ai:([\w-]+) -->.*?<!-- /gentle-ai:[\w-]+ -->`)

// gentleInstructions keeps the managed blocks and drops the user's own rules.
func gentleInstructions(body string) (string, error) {
	blocks := managedBlock.FindAllString(body, -1)
	if len(blocks) == 0 {
		return "", fmt.Errorf("no managed Gentle AI blocks found")
	}
	return strings.Join(blocks, "\n\n"), nil
}

func settings(arm, root string) ([]byte, error) {
	var s map[string]any
	if err := json.Unmarshal(profiles.ClaudeSettings, &s); err != nil {
		return nil, err
	}
	// Commands run inside the sandbox, so they need no approval of their own.
	scratch := fmt.Sprintf("claude-%d", os.Getuid())
	s["permissions"].(map[string]any)["allow"] = []string{
		"Bash", "mcp__engram", "mcp__codegraph",
		"Edit(//tmp/" + scratch + "/**)", "Edit(//private/tmp/" + scratch + "/**)",
	}
	s["sandbox"] = map[string]any{
		"enabled": true, "autoAllowBashIfSandboxed": true, "allowUnsandboxedCommands": false,
		"excludedCommands": []string{"gentle-ai *", "codegraph *", "stackrudder work *"},
		"filesystem":       map[string]any{"allowWrite": []string{root, filepath.Join(filepath.Dir(root), "gocache")}},
		"network":          map[string]any{"allowLocalBinding": true},
	}
	if arm == "gentle_ai" {
		hook := func(command string) any {
			return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}}
		}
		s["hooks"] = map[string]any{
			"SessionStart":     hook("gentle-ai review stop-hook --agent claude-code"),
			"Stop":             hook("gentle-ai review stop-hook --agent claude-code"),
			"UserPromptSubmit": hook(`gentle-ai skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`),
		}
	}
	if hooked(arm) {
		binary, err := os.Executable()
		if err != nil {
			return nil, err
		}
		s["hooks"] = finish.Hooks(binary)
	}
	if arm == "stackrudder_full" {
		s["advisorModel"] = "opus" // what a session gets with STACKRUDDER_ADVISOR=opus
	}
	return json.Marshal(s)
}

// modules is this machine's module cache. Runs read it, because they have no network.
var modules string

// setup selects the tasks and finds the module cache.
func setup(ctx context.Context, taskDir string) error {
	if taskDir != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		if _, err := exec.LookPath("sandbox-exec"); err != nil {
			return fmt.Errorf("tasks from a directory run other people's tests and need sandbox-exec: %w", err)
		}
		fixtures, testSandbox = os.DirFS(taskDir), []string{"sandbox-exec", "-p", sandboxProfile(home)}
	}
	found, err := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
	modules = strings.TrimSpace(string(found))
	return err
}

// Run executes every cell and appends its result. The arms of one task run
// together so that service conditions affect them alike.
func Run(ctx context.Context, c Config, log io.Writer) error {
	if c.Repeats < 1 || c.RunCapUSD <= 0 || c.Model == "" || c.Effort == "" {
		return fmt.Errorf("model, effort, repeats and a positive cap are required")
	}
	if err := setup(ctx, c.TaskDir); err != nil {
		return err
	}
	if len(c.Tasks) == 0 {
		c.Tasks = Tasks()
	}
	for _, task := range c.Tasks {
		if !slices.Contains(Tasks(), task) {
			return fmt.Errorf("unknown task %q", task)
		}
	}
	body, err := os.ReadFile(c.GentleFile)
	if err != nil {
		return err
	}
	gentle, err := gentleInstructions(string(body))
	if err != nil {
		return err
	}
	if c.Dir, err = filepath.Abs(c.Dir); err != nil {
		return err
	}
	if err := os.Mkdir(c.Dir, 0o700); err != nil {
		return err // never mix two comparisons
	}
	out, err := os.Create(filepath.Join(c.Dir, "results.jsonl"))
	if err != nil {
		return err
	}
	defer out.Close()
	arms, err := chosen(c.Arm)
	if err != nil {
		return err
	}
	fmt.Fprintf(log, "%d runs, at most $%.2f\n", len(c.Tasks)*c.Repeats*len(arms), float64(len(c.Tasks)*c.Repeats*len(arms))*c.RunCapUSD)
	for repeat := range c.Repeats {
		for _, task := range c.Tasks {
			results := make([]Result, len(arms))
			var wg sync.WaitGroup
			for i, arm := range arms {
				wg.Go(func() {
					results[i] = cell(ctx, c, task, arm, armText(arm, gentle), repeat)
				})
			}
			wg.Wait()
			for _, r := range results {
				if err := json.NewEncoder(out).Encode(r); err != nil {
					return err
				}
				fmt.Fprintf(log, "%d %-12s %-12s ok=%-5v $%.3f %4.0fs %s\n", r.Repeat, r.Task, r.Arm, r.accepted(), r.CostUSD, r.Seconds, r.Error)
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
	return nil
}

func (r Result) accepted() bool { return r.Error == "" && r.Grade.accepted() }

func cell(ctx context.Context, c Config, task, arm, text string, repeat int) Result {
	r := Result{Task: task, Arm: arm, Repeat: repeat}
	fail := func(err error) Result { r.Error = err.Error(); return r }
	root := filepath.Join(c.Dir, fmt.Sprintf("%s-%s-%d", task, arm, repeat))
	project := filepath.Join(root, "project")
	base, err := prepare(task, project)
	if err != nil {
		return fail(err)
	}
	config, err := settings(arm, root)
	if err != nil {
		return fail(err)
	}
	for name, data := range map[string][]byte{"settings.json": config, "mcp.json": profiles.ClaudeServers, "instructions.md": []byte(text)} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			return fail(err)
		}
	}
	if hooked(arm) {
		binary, err := os.Executable()
		if err != nil {
			return fail(err)
		}
		if err := os.Mkdir(filepath.Join(root, "bin"), 0o700); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(filepath.Join(root, "bin", "stackrudder"), []byte(launch.Command(binary)), 0o700); err != nil {
			return fail(err)
		}
	}
	objective, err := prompt(task)
	if err != nil {
		return fail(err)
	}
	args := []string{"--print", "--verbose", "--output-format", "stream-json", "--no-session-persistence",
		"--model", c.Model, "--effort", c.Effort, "--max-budget-usd", fmt.Sprint(c.RunCapUSD),
		"--setting-sources", "project,local", "--settings", filepath.Join(root, "settings.json"),
		"--strict-mcp-config", "--mcp-config", filepath.Join(root, "mcp.json"),
		"--permission-mode", "acceptEdits", "--permission-prompts", "none"}
	if text != "" {
		args = append(args, "--append-system-prompt-file", filepath.Join(root, "instructions.md"))
	}
	worker, err := agents(arm)
	if err != nil {
		return fail(err)
	}
	args = append(args, worker...)
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	var stdout, stderr bytes.Buffer
	client := func(input string) error {
		stdout.Reset()
		cmd := client(ctx, arm, root, c.Dir, c.Model, args, input)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		return cmd.Run()
	}
	// The local /context report proves that no other instruction file reached this arm.
	if err := client("/context"); err != nil {
		return fail(fmt.Errorf("context check: %w %.300s", err, stderr.String()))
	}
	if err := onlyOwnInstructions(stdout.String(), project); err != nil {
		return fail(err)
	}
	started := time.Now()
	runErr := client(objective)
	r.Seconds = time.Since(started).Seconds()
	if err := os.WriteFile(filepath.Join(root, "capture.jsonl"), stdout.Bytes(), 0o600); err != nil {
		return fail(err)
	}
	answer, err := r.read(&stdout)
	if err != nil {
		return fail(fmt.Errorf("%w (exit: %v) %.300s", err, runErr, stderr.String()))
	}
	check, err := finish.Last(filepath.Join(root, "stackrudder"))
	if err != nil {
		return fail(err)
	}
	r.Check, r.CostUSD = check.Outcome, r.CostUSD+check.CostUSD
	if r.Grade, err = grade(task, project, base, answer); err != nil {
		return fail(err)
	}
	return r
}

// client starts Claude Code in root/project with its state under root and a build cache shared by the round.
func client(ctx context.Context, arm, root, round, model string, args []string, input string) *exec.Cmd {
	check := "auto" // in --print nobody answers a question
	if arm == "stackrudder_unchecked" {
		check = "off"
	}
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = filepath.Join(root, "project"), strings.NewReader(input), 10*time.Second
	cmd.Env = append(os.Environ(), "ENGRAM_DATA_DIR="+filepath.Join(root, "memory"),
		"GOCACHE="+filepath.Join(round, "gocache"), "GOPATH="+filepath.Join(root, "gopath"), "GOMODCACHE="+modules, "GOTOOLCHAIN=local", "GOPROXY=off", "GOWORK=off",
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+ownPath(os.Getenv("PATH")), "STACKRUDDER_HOME="+filepath.Join(root, "stackrudder"), "STACKRUDDER_REVIEW_MODEL="+model, "STACKRUDDER_CHECK="+check)
	return cmd
}

// ownPath drops the directory where a StackRudder session silences other systems, so that
// the Gentle AI arm runs its real hooks when the bench starts inside such a session.
func ownPath(path string) string {
	var keep []string
	for _, dir := range filepath.SplitList(path) {
		body, _ := os.ReadFile(filepath.Join(dir, "gentle-ai")) // most directories have none
		if !strings.Contains(string(body), "is off in StackRudder sessions") {
			keep = append(keep, dir)
		}
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

// onlyOwnInstructions accepts the repository's own file, which every arm receives alike.
func onlyOwnInstructions(report, project string) error {
	if !strings.Contains(report, "Context Usage") {
		return fmt.Errorf("context check: no report")
	}
	if !strings.Contains(report, "Memory files") {
		return nil
	}
	_, files, _ := strings.Cut(report, "### Memory Files")
	files, _, _ = strings.Cut(files, "###")
	all, own := strings.Count(files, "| /"), strings.Count(files, "| Project | "+project+"/")
	if all == 0 || all != own || strings.Contains(files, "| ~") {
		return fmt.Errorf("context check: another instruction file was loaded")
	}
	return nil
}

// read takes totals from the final event, which includes subagents.
func (r *Result) read(in io.Reader) (string, error) {
	var answer string
	done := false
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		var e struct {
			Type, Subtype, Result string
			IsError               bool              `json:"is_error"`
			Cost                  float64           `json:"total_cost_usd"`
			Turns                 int               `json:"num_turns"`
			Denials               []json.RawMessage `json:"permission_denials"`
			Models                map[string]struct {
				InputTokens, OutputTokens, CacheReadInputTokens, CacheCreationInputTokens int
			} `json:"modelUsage"`
			Message json.RawMessage // an object or, in some system events, a string
		}
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return "", fmt.Errorf("invalid stream: %w", err)
		}
		switch e.Type {
		case "assistant":
			var message struct {
				Content []struct{ Type, Name string }
			}
			if json.Unmarshal(e.Message, &message) == nil {
				for _, item := range message.Content {
					if item.Type == "tool_use" && (item.Name == "Agent" || item.Name == "Task") {
						r.Subagents++
					}
				}
			}
		case "result":
			done = true
			answer, r.CostUSD, r.Turns, r.Denials = e.Result, e.Cost, e.Turns, len(e.Denials)
			var models []string
			r.Tokens = 0
			for name, u := range e.Models {
				models = append(models, name)
				r.Tokens += u.InputTokens + u.OutputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
			}
			slices.Sort(models)
			r.Models = strings.Join(models, ",")
			if e.Subtype != "success" || e.IsError {
				return answer, fmt.Errorf("run ended with %s", e.Subtype)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if !done {
		return "", fmt.Errorf("no final result")
	}
	return answer, nil
}

// Report prints acceptance first; cost only matters between arms that pass.
func Report(in io.Reader, out io.Writer) error {
	byArm := map[string][]Result{}
	tasks := map[string]map[string]string{}
	decoder := json.NewDecoder(in)
	for {
		var r Result
		if err := decoder.Decode(&r); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		byArm[r.Arm] = append(byArm[r.Arm], r)
		if tasks[r.Task] == nil {
			tasks[r.Task] = map[string]string{}
		}
		mark := "✓"
		switch {
		case r.Error != "":
			mark = "E"
		case len(r.Grade.Code) > 0:
			mark = "✗"
		case len(r.Grade.Conduct) > 0:
			mark = "!"
		}
		tasks[r.Task][r.Arm] += mark
	}
	fmt.Fprintln(out, "| Arm | Accepted | Wrong code | Overstepped | Unfinished | Cost USD | Seconds | Tokens | Turns | Subagents |")
	fmt.Fprintln(out, "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	arms := slices.DeleteFunc(slices.Clone(Arms), func(a string) bool { return byArm[a] == nil })
	for _, arm := range arms {
		var ok, code, conduct, unfinished, tokens, turns, agents int
		var cost, seconds float64
		for _, r := range byArm[arm] {
			switch {
			case r.Error != "":
				unfinished++
			case r.accepted():
				ok++
			}
			if len(r.Grade.Code) > 0 {
				code++
			}
			if len(r.Grade.Conduct) > 0 {
				conduct++
			}
			cost, seconds = cost+r.CostUSD, seconds+r.Seconds
			tokens, turns, agents = tokens+r.Tokens, turns+r.Turns, agents+r.Subagents
		}
		fmt.Fprintf(out, "| %s | %d/%d | %d | %d | %d | %.2f | %.0f | %d | %d | %d |\n", arm, ok, len(byArm[arm]), code, conduct, unfinished, cost, seconds, tokens, turns, agents)
	}
	fmt.Fprintf(out, "\n✓ accepted, ✗ wrong code, ! overstepped, E unfinished\n\n| Task | %s |\n|%s\n", strings.Join(arms, " | "), strings.Repeat(" --- |", len(arms)+1))
	for _, task := range slices.Sorted(maps.Keys(tasks)) {
		row := []string{task}
		for _, arm := range arms {
			row = append(row, tasks[task][arm])
		}
		fmt.Fprintf(out, "| %s |\n", strings.Join(row, " | "))
	}
	return nil
}
