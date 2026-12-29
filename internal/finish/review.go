package finish

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

const reviewPrompt = `Another engineer worked on the request below and reports it as finished. You are the independent check before the user relies on it. You are in a disposable copy of the project.

Look for behavior that the request asks for, or that existing users of this code rely on, and that the change gets wrong or leaves out. Read first: the change, the code around it, and the inputs and callers the request reaches. Build or run tests only to prove a concrete suspicion that reading gave you, since a build of a large project takes minutes; when reading leaves no suspicion, accept without building.

You may reject only with proof: a test that fails on the delivered code. Put it in a new file with "stackrudder_proof" in its name, where the project's test tool finds it, and run only that test with one plain command from the project root, without pipes or redirections. Choose output that explicitly shows which test ran or how many passed, including on a later rerun (use go test -v -count=1 for Go). See it fail for the reason you claim, not because it does not build. Use only names that existed before the change or that the request gives, so that any correct solution could pass. Assert what the request states or what follows from it and from the project's documented behavior. Where the request leaves a choice open, such as wording, names or design, every reasonable choice is correct. Change no other file and install nothing. The copy has no network, so a command that downloads something fails or waits: run the tools already installed in the project instead.

Accepting is a normal result. Answer "pass" when the request only asked for part of the work, when your tests pass, or when the project has no way to run a test. Give one sentence with what you read or ran, and say so when no test could run. If a serious doubt remains that you could not prove, add it in a second sentence: the user sees it and the change is still accepted.

Answer with the verdict. For "defect", leave only failing tests in the file, then run the command once more on its own: the program that called you reads that run as the proof and drops the defect without it. Give the file's path from the project root, that exact command and one sentence with the reason.

Separately, list up to three maintainability notes that a careful reviewer would raise on this change in a pull request, such as an unclear name, duplicated logic or a fragile design, each in one sentence with its file. They never reject the change, so leave the list empty unless a note is worth the user's time. When a note is about code the change did not touch, start it with "Pre-existing:".

<conversation>
%s</conversation>

<delivered_change>
%s
</delivered_change>
`

const reviewSchema = `{"type":"object","additionalProperties":false,"required":["verdict","reason","file","command","notes"],"properties":{"verdict":{"enum":["pass","defect"]},"reason":{"type":"string"},"file":{"type":"string"},"command":{"type":"string"},"notes":{"type":"array","items":{"type":"string"}}}}`

type verdict struct {
	Verdict, Reason, File, Command string
	Notes                          []string
	test, output                   string    // read by this program, not reported by the reviewer
	ran                            []toolRun // the reviewer's commands
	tokens                         int       // read and written, where the client reports no cost
	looked                         bool      // a command or a file read of the reviewer succeeded
	left                           error     // why a copy of the project stayed on disk
	tree                           string    // the files the reviewer got, taken just before the copy
}

func (v verdict) handoff() string {
	return fmt.Sprintf(`An independent check of your change found a possible defect: %s

This test, %s, fails on your code:
%s

Command: %s
Output:
%s

Judge it against the user's request. If it shows something the request asks for, or that existing users rely on, add the test to the project in its usual place and style, under a name of its own, fix the cause and run the affected tests. If it asks for more than that, leave the code as it is and tell the user in one sentence. When you stop, StackRudder puts its file back beside yours and runs it again on your code, so the two must not clash.`,
		v.Reason, v.File, "```\n"+v.test+"\n```", v.Command, limit(v.output, 3_000))
}

func (e session) review(client string, turns []turn, change, model, effort string, deep bool) (verdict, float64, error) {
	var conversation strings.Builder
	for _, t := range turns {
		fmt.Fprintf(&conversation, "<user>\n%s\n</user>\n", t.User)
		if t.Agent != "" {
			fmt.Fprintf(&conversation, "<engineer>\n%s\n</engineer>\n", t.Agent)
		}
	}
	return e.reviewer(client, fmt.Sprintf(reviewPrompt, conversation.String(), change)+focus(change), model, effort, deep, nil)
}

// ownClient is the client the session runs in.
func ownClient() (own, other string) {
	if codex() {
		return "codex", "claude"
	}
	return "claude", "codex"
}

// reviewers are the clients that check a change: the user's choice, or else the session's
// own, joined by the other one where a missed defect costs most, since each finds defects
// the other misses. An other client that is not installed is left out.
func reviewers(deep bool) []string {
	own, other := ownClient()
	switch chosen := os.Getenv("STACKRUDDER_REVIEWER"); chosen {
	case "claude", "codex":
		return []string{chosen}
	case "both":
		return []string{own, other}
	}
	if _, err := exec.LookPath(other); deep && err == nil {
		return []string{own, other}
	}
	return []string{own}
}

// reviewAll runs each reviewer at once, each in its own copy. A defect one of them proves
// wins over the others' pass; the record names every model and counts every cost.
func (e session) reviewAll(turns []turn, change string, whole bool) (verdict, float64, string, error) {
	type result struct {
		v     verdict
		cost  float64
		model string
		err   error
	}
	deep := whole || deepReview(change)
	clients := reviewers(deep)
	results := make([]result, len(clients))
	var wg sync.WaitGroup
	for i, client := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			model, effort := e.reviewChoice(client, deepReview(change))
			v, cost, err := e.review(client, turns, change, model, effort, deep)
			results[i] = result{v, cost, strings.TrimSpace(model + " " + effort), err}
		}()
	}
	wg.Wait()
	chosen := slices.IndexFunc(results, func(r result) bool { return r.err == nil && r.v.Verdict == "defect" })
	if chosen < 0 {
		chosen = max(slices.IndexFunc(results, func(r result) bool { return r.err == nil }), 0)
	}
	r := results[chosen]
	var models []string
	for i, other := range results {
		if len(results) > 1 {
			models = append(models, clients[i]+" "+other.model)
		}
		if i == chosen {
			continue
		}
		r.cost += other.cost
		r.v.tokens += other.v.tokens
		r.v.left = errors.Join(r.v.left, other.v.left)
		for _, n := range other.v.Notes {
			if !slices.Contains(r.v.Notes, n) {
				r.v.Notes = append(r.v.Notes, n)
			}
		}
	}
	if len(models) > 0 {
		r.model = strings.Join(models, " + ")
	}
	return r.v, r.cost, r.model, r.err
}

type focusArea struct {
	paths *regexp.Regexp
	text  string
}

var (
	changedFile = regexp.MustCompile(`(?m)^diff --git a/(\S+) b/`)
	focusAreas  = []focusArea{
		{regexp.MustCompile(`(?i)(^|[/_.-])(auth\w*|login|session|security|permissions?|acl|policy|crypto)([/_.-]|$)|^\.github/workflows/`),
			"It changes a control, such as access, permissions or a CI gate. Act as someone trying to get past it: other roles, missing or empty or malformed input, another path to the same action, and a failure that lets everything through."},
		{regexp.MustCompile(`(?i)(^|[/_.-])(migrations?|schema)([/_.-]|$)|\.sql$`),
			"It changes stored data or its format. Try the rows and files that already exist, an empty table, and running it twice."},
		{regexp.MustCompile(`(?i)(^|[/_.-])(payments?|billing|invoices?|money|prices?|refunds?)([/_.-]|$)`),
			"It handles money. Try rounding, zero and negative amounts, other currencies, and the same request sent twice."},
	}
)

// focus points the reviewer at the risks of the paths the change touches.
func focus(change string) string {
	var files []string
	for _, m := range changedFile.FindAllStringSubmatch(change, -1) {
		files = append(files, m[1])
	}
	text := ""
	for _, area := range focusAreas {
		if slices.ContainsFunc(files, area.paths.MatchString) {
			text += "\n" + area.text
		}
	}
	if edited := editedTests(change); len(edited) > 0 {
		text += "\nIt removes or changes lines of tests that existed before: " + strings.Join(edited, ", ") +
			". Check that none was weakened to pass, such as a removed or loosened assertion, a changed expected value or a skipped test, unless the request asks for it."
	}
	if text == "" {
		return ""
	}
	return "\nWhere to look hardest:" + text + "\n"
}

// editedTests lists the test files that existed before the change and lost lines in it.
func editedTests(change string) []string {
	var edited []string
	for _, part := range strings.Split("\n"+change, "\ndiff --git ")[1:] {
		m := changedFile.FindStringSubmatch("diff --git " + part)
		if m == nil || !testFile.MatchString(m[1]) || strings.Contains(part, "\nnew file mode") {
			continue
		}
		for _, line := range strings.Split(part, "\n") {
			if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				edited = append(edited, m[1])
				break
			}
		}
	}
	return edited
}

var errSignal, errSilent = errors.New("stopped by a signal"), errors.New("the reviewer went silent")

// active passes the reviewer's output on and keeps when it last wrote.
type active struct {
	w  io.Writer
	at atomic.Int64
}

func (a *active) Write(p []byte) (int, error) {
	a.at.Store(time.Now().UnixNano())
	return a.w.Write(p)
}

// reviewer starts the session's client on input in a disposable copy of the project,
// after setup, when given, prepared that copy.
func (e session) reviewer(client, input, model, effort string, deep bool, setup func(project string) error) (v verdict, cost float64, err error) {
	// A signal ends the reviewer like the time limit does, so the copy is still removed. One
	// that this process was started to ignore, as with nohup, stays ignored.
	signals := append(slices.DeleteFunc([]os.Signal{syscall.SIGINT, syscall.SIGHUP}, signal.Ignored), syscall.SIGTERM)
	ended, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	limit := reviewLimit(client, deep)
	ceiling, cancel := context.WithTimeout(ended, limit)
	defer cancel()
	ctx, quiet := context.WithCancelCause(ceiling)
	defer quiet(nil)
	scratch, remove, err := newCopy(ctx)
	if err != nil {
		return verdict{}, 0, err
	}
	defer func() {
		v.left = remove()
		if ended.Err() != nil {
			err = fmt.Errorf("%w: %w", errSignal, context.Cause(ended))
		}
	}()
	project := filepath.Join(scratch, "project")
	tree, _ := e.tree.Take() // shortcut: without it the record takes the tree after the review
	if err := e.tree.CopyTo(ctx, project); err != nil {
		return verdict{}, 0, err
	}
	if setup != nil {
		if err := setup(project); err != nil {
			return verdict{}, 0, err
		}
	}
	reviewer, read := claudeReviewer, readReview
	if client == "codex" {
		reviewer, read = codexReviewer, readCodexReview
	}
	args, err := reviewer(scratch, effort)
	if err != nil {
		return verdict{}, 0, err
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	cmd := exec.CommandContext(ctx, client, args...)
	cmd.Dir, cmd.Stdin = project, strings.NewReader(input)
	// Claude Code's sandbox would give it the temporary folder that the user's other sessions share.
	temp := filepath.Join(scratch, "tmp")
	if err := os.Mkdir(temp, 0o700); err != nil {
		return verdict{}, 0, err
	}
	// The reviewer's own session is not reviewed.
	cmd.Env = append(os.Environ(), "STACKRUDDER_CHECK=off", "TMPDIR="+temp, "CLAUDE_CODE_TMPDIR="+temp)
	ownGroup(cmd)
	cmd.WaitDelay = 5 * time.Second // a child that keeps the output open does not hold the hook
	var stdout, stderr bytes.Buffer
	out := &active{w: &stdout}
	out.at.Store(time.Now().UnixNano())
	cmd.Stdout, cmd.Stderr = out, &stderr
	idle := idleLimit
	go func() { // every event, such as a command that finished, shows the reviewer still works
		tick := time.NewTicker(idle / 10)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if time.Since(time.Unix(0, out.at.Load())) > idle {
					quiet(errSilent)
					return
				}
			}
		}
	}()
	runErr := cmd.Run()
	stream := stdout.Bytes()
	if exit, ok := runErr.(*exec.ExitError); ok {
		exit.Stderr = stderr.Bytes()
	}
	// Kept with the session, so a rejected proof can be explained later.
	log := "review.jsonl"
	if own, _ := ownClient(); client != own { // its own log, beside the session client's
		log = "review-" + client + ".jsonl"
	}
	if err := os.WriteFile(filepath.Join(e.dir, log), stream, 0o600); err != nil {
		return verdict{}, 0, err
	}
	if errors.Is(context.Cause(ctx), errSilent) {
		return verdict{}, 0, fmt.Errorf("stopped: the reviewer was silent for %s", idle)
	}
	if ctx.Err() != nil {
		return verdict{}, 0, fmt.Errorf("stopped after %s", limit)
	}
	v, cost, err = read(stream, project, e.tree.Root)
	v.tree = tree
	if err != nil {
		if why := cause(stream, runErr); why != "" {
			err = fmt.Errorf("%s (%w)", why, errors.Join(err, runErr))
		} else {
			err = errors.Join(err, runErr)
		}
	}
	return v, cost, err
}

// cause is the client's own first words when it failed, such as a missing login or an
// unknown option, which it writes to its error output or as plain text among its events.
func cause(stream []byte, runErr error) string {
	var text []byte
	if exit, ok := runErr.(*exec.ExitError); ok {
		text = exit.Stderr
	}
	for _, line := range bytes.Split(append(text, append([]byte("\n"), stream...)...), []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) > 0 && line[0] != '{' {
			return limit(string(line), 200)
		}
	}
	return ""
}

// reviewEffort is the user's choice, or else fallback.
func reviewEffort(fallback string) string {
	if own := os.Getenv("STACKRUDDER_REVIEW_EFFORT"); own != "" {
		return own
	}
	return fallback
}

// lockfile is written by a tool, so its size says nothing about the change.
var lockfile = regexp.MustCompile(`(^|/)(go\.sum|package-lock\.json|pnpm-lock\.yaml|yarn\.lock|bun\.lockb?|Cargo\.lock|poetry\.lock|uv\.lock|Gemfile\.lock|composer\.lock)$`)

// deepReview is a change where a missed defect costs most: one to a risky path, or more
// than 400 changed lines in files that count.
func deepReview(change string) bool {
	lines, counts := 0, false
	for line := range strings.Lines(change) {
		if m := changedFile.FindStringSubmatch(line); m != nil {
			if riskyFile(m[1]) {
				return true
			}
			counts = !lockfile.MatchString(m[1]) && len(counted([]string{m[1]})) > 0
		} else if counts && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")) && !strings.HasPrefix(line, "+++") && !strings.HasPrefix(line, "---") {
			lines++
		}
	}
	return lines > 400
}

// reviewChoice picks the reviewer's model and effort, unless the user set them. In Claude
// Code, Sonnet at low effort found all ten known defects that Opus found, sooner and for a
// third of the cost; a deep review gets the session's model at medium. A Haiku session keeps
// Haiku. Codex keeps the session's model at medium, the only setting measured there.
func (e session) reviewChoice(client string, deep bool) (model, effort string) {
	own, best := (client == "codex") == codex(), Best(nil)
	chosen := os.Getenv("STACKRUDDER_REVIEW_MODEL")
	if !own { // that setting names a model of the session's client, unless the user chose the other alone
		other := os.Getenv(OtherModel)
		if other == "" && os.Getenv("STACKRUDDER_REVIEWER") == client {
			other = chosen
		}
		chosen = other
	}
	switch {
	case chosen != "":
		model = chosen
	case own:
		model = e.sessionModel()
	case client == "codex":
		if model = codexModel("-astra"); model == "" || !best {
			model = codexModel("")
		}
	case deep || best:
		model = "opus"
	}
	if client == "codex" || deep {
		return model, reviewEffort("medium")
	}
	switch {
	case chosen != "":
	case best && model == "": // the session's model is not known
		model = "opus"
	case !best && !strings.Contains(strings.ToLower(model), "haiku"):
		model = "sonnet"
	}
	return model, reviewEffort("low")
}

// codexModel is the newest model Codex lists whose name ends in suffix: any for a Codex
// reviewer of a Claude session, "-sol" for a worker. Empty, and so Codex's own default,
// before Codex has fetched its list.
func codexModel(suffix string) string { return CodexModelIn(CodexHome(), suffix) }

// CodexModelIn is the newest model that the Codex in home lists whose name ends in suffix.
func CodexModelIn(home, suffix string) string {
	var catalog struct {
		Models []struct{ Slug, Visibility string }
	}
	body, _ := os.ReadFile(filepath.Join(home, "models_cache.json"))
	_ = json.Unmarshal(body, &catalog) // a list that cannot be read leaves Codex's default
	for _, m := range catalog.Models {
		if m.Visibility == "list" && strings.HasSuffix(m.Slug, suffix) {
			return m.Slug
		}
	}
	return ""
}

func claudeReviewer(scratch, effort string) ([]string, error) {
	settings, err := reviewSettings(scratch)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(scratch, "settings.json")
	return []string{"--print", "--verbose", "--output-format", "stream-json", "--no-session-persistence", "--effort", effort,
		"--max-budget-usd", "2", "--setting-sources", "project,local", "--settings", file, "--strict-mcp-config",
		"--disallowedTools", "Agent", "--permission-mode", "acceptEdits", "--permission-prompts", "none", "--json-schema", reviewSchema}, os.WriteFile(file, settings, 0o600)
}

// codexReviewer leaves out the user's configuration, because of its MCP servers.
// shortcut: that also drops a custom model provider, and the check then reports that it did not finish; pass the provider on when someone needs it.
func codexReviewer(scratch, effort string) ([]string, error) {
	file := filepath.Join(scratch, "schema.json")
	args := []string{"exec", "--json", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--disable", "hooks",
		"--sandbox", "workspace-write", "-c", "model_reasoning_effort=" + strconv.Quote(effort), "--output-schema", file}
	if dir := goCache(); dir != "" {
		args = append(args, "--add-dir", dir)
	}
	// Without the user's configuration a login kept in the system keyring is not found.
	if store := authStore(); store != "" {
		args = append(args, "-c", "cli_auth_credentials_store="+strconv.Quote(store))
	}
	return fastCodex(args), os.WriteFile(file, []byte(reviewSchema), 0o600)
}

var authStoreLine = regexp.MustCompile(`(?m)^\s*cli_auth_credentials_store\s*=\s*"([a-z]+)"`)

// CodexHome is the directory of the user's Codex, or empty when no home directory is known.
func CodexHome() string {
	if home := os.Getenv("CODEX_HOME"); home != "" {
		return home
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, ".codex")
}

// authStore reads where the user's Codex keeps its login, from the top of its config.toml.
func authStore() string {
	home := CodexHome()
	if home == "" {
		return ""
	}
	config, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return ""
	}
	if table := bytes.Index(config, []byte("\n[")); table >= 0 { // keys after a table header belong to it
		config = config[:table]
	}
	if m := authStoreLine.FindSubmatch(config); m != nil {
		return string(m[1])
	}
	return ""
}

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

// shellScript returns the script in a command such as: /bin/zsh -lc 'go test .'
func shellScript(command string) string {
	shell, word, ok := strings.Cut(command, " -lc ")
	if !ok || strings.ContainsAny(shell, " \t\n;&|") || !slices.Contains([]string{"bash", "sh", "zsh"}, filepath.Base(shell)) {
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

// goCache is empty without Go, which cannot build when its cache is out of reach.
func goCache() string {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if dir := strings.TrimSpace(string(out)); err == nil && filepath.IsAbs(dir) {
		return dir
	}
	return ""
}

// reviewSettings confines the reviewer to its copy, with no network beyond this machine.
func reviewSettings(scratch string) ([]byte, error) {
	var s map[string]any
	if err := json.Unmarshal(profiles.ClaudeSettings, &s); err != nil {
		return nil, err
	}
	writable := []string{scratch}
	if dir := goCache(); dir != "" {
		writable = append(writable, dir)
	}
	s["permissions"].(map[string]any)["allow"] = []string{"Bash"}
	if Quick(nil) {
		s["fastMode"] = true
	}
	s["sandbox"] = map[string]any{
		"enabled": true, "autoAllowBashIfSandboxed": true, "allowUnsandboxedCommands": false,
		"filesystem": map[string]any{"allowWrite": writable},
		"network":    map[string]any{"allowLocalBinding": true},
	}
	return json.Marshal(s)
}
