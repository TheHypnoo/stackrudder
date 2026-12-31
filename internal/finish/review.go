package finish

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

const reviewPrompt = `%s You are the independent check before the user relies on it. You are in a disposable copy of the project.

Look for behavior that the request asks for, or that existing users of this code rely on, and that the change gets wrong or leaves out. Read first: the change, the code around it, and the inputs and callers the request reaches. Build or run tests only to prove a concrete suspicion that reading gave you, since a build of a large project takes minutes; when reading leaves no suspicion, accept without building.

You may reject only with proof: a test that fails on the delivered code. Put it in a new file with "stackrudder_proof" in its name, where the project's test tool finds it, and run only that test with one plain command from the project root, without pipes or redirections. Choose output that explicitly shows which test ran or how many passed, including on a later rerun (use go test -v -count=1 for Go). See it fail for the reason you claim, not because it does not build. Use only names that existed before the change or that the request gives, so that any correct solution could pass. Assert what the request states or what follows from it and from the project's documented behavior. Where the request leaves a choice open, such as wording, names or design, every reasonable choice is correct. Change no other file and install nothing. The copy has no network, so a command that downloads something fails or waits: run the tools already installed in the project instead.

Accepting is a normal result. Answer "pass" when the request only asked for part of the work, when your tests pass, or when the project has no way to run a test. Give one sentence with what you read or ran, and say so when no test could run. If a serious doubt remains that you could not prove, add it in a second sentence: the user sees it and the change is still accepted.

Answer with the verdict. For "defect", leave only failing tests in the file, then run the command once more on its own: the program that called you reads that run as the proof and drops the defect without it. Give the file's path from the project root, that exact command and one sentence with the reason.

Separately, list up to three maintainability notes that a careful reviewer would raise on this change in a pull request, such as an unclear name, duplicated logic or a fragile design, each in one sentence with its file. They never reject the change, so leave the list empty unless a note is worth the user's time. When a note is about code the change did not touch, start it with "Pre-existing:".

Last, "decision" holds at most one design problem of this change that the user should decide on. The code can be right today and still have one: the same rule or state is kept in two places, every later change has to remember a step, what is stored or published will be hard to change, or it breaks with the way the project is deployed. Write such a problem here and not in the notes; a problem your failing test already shows is not repeated here. It never rejects the change. Give the files that would change, from the project root and without line numbers, the problem in one sentence, a concrete case and what changing it now would cost. The case is a situation in which this design fails or becomes expensive, and it follows from the request, the code, its documents or its deployment. An invented requirement, a scale or speed that nothing in the project mentions, a preference and a limit that the user chose or accepted are not cases. It interrupts the user, so the case must do real harm, such as wrong amounts, lost or unreadable data, access that should have ended or work that silently does not happen; a small cleanup belongs in the notes. Most changes have none: then leave its texts and list empty.

<conversation>
%s</conversation>

<delivered_change>
%s
</delivered_change>
`

const reviewSchema = `{"type":"object","additionalProperties":false,"required":["verdict","reason","file","command","notes","decision"],"properties":{"verdict":{"enum":["pass","defect"]},"reason":{"type":"string"},"file":{"type":"string"},"command":{"type":"string"},"notes":{"type":"array","items":{"type":"string"}},"decision":{"type":"object","additionalProperties":false,"required":["files","problem","case","cost"],"properties":{"files":{"type":"array","items":{"type":"string"}},"problem":{"type":"string"},"case":{"type":"string"},"cost":{"type":"string"}}}}}`

type verdict struct {
	Verdict, Reason, File, Command string
	Notes                          []string
	Decision                       decision
	decisions                      []string  // the reviewers' decisions that name a real file and a case
	test, output                   string    // read by this program, not reported by the reviewer
	ran                            []toolRun // the reviewer's commands
	tokens                         int       // read and written, where the client reports no cost
	looked                         bool      // a command or a file read of the reviewer succeeded
	left                           error     // why a copy of the project stayed on disk
	tree                           string    // the files the reviewer got, taken just before the copy
}

// decision is a design problem that no test can show, which the user decides on.
type decision struct {
	Files               []string
	Problem, Case, Cost string
}

// decided keeps the reviewer's decision when it names files of the project and a concrete
// case, which stand in for the failing test. Without them it is an opinion: a note.
func (v verdict) decided(project string) verdict {
	d := v.Decision
	line := func(s string) string { return sentences(strings.Join(strings.Fields(s), " "), 500) }
	problem, when, cost := line(d.Problem), line(d.Case), line(d.Cost)
	if problem == "" || !v.looked && v.Verdict != "defect" { // a proven defect shows it ran the code
		return v
	}
	real := len(d.Files) > 0
	for _, f := range d.Files {
		info, err := os.Stat(filepath.Join(project, f))
		real = real && filepath.IsLocal(f) && err == nil && !info.IsDir()
	}
	if len(d.Files) > 0 {
		problem = line(strings.Join(d.Files, ", ")) + ": " + problem
	}
	if !real || when == "" || cost == "" {
		v.Notes = append([]string{strings.TrimSpace(problem + " " + when)}, v.Notes...)
		return v
	}
	v.decisions = []string{problem + " Case: " + when + " Cost of changing it: " + cost}
	return v
}

func (v verdict) handoff() string {
	return fmt.Sprintf(`An independent check of your change found a possible defect: %s

This test, %s, fails on your code:
%s

Command: %s
Output:
%s

Judge it against the user's request. If it shows something the request asks for, or that existing users rely on, add the test to the project in its usual place and style, under a name of its own, fix the cause and run the affected tests. If it asks for more than that, leave the code as it is and tell the user in one sentence. Only if the user then decides to leave a real problem, run stackrudder accept 'the problem and why it stays', so that later reviews do not raise it again. When you stop, StackRudder puts its file back beside yours and runs it again on your code, so the two must not clash.`,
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
	scope := e.partial
	if scope == "" {
		scope = "Another engineer worked on the request below and reports it as finished."
	}
	if e.foreign {
		scope = pullScope
	}
	return e.reviewer(client, fmt.Sprintf(reviewPrompt, scope, conversation.String(), change)+focus(change)+e.known, model, effort, deep, nil)
}

// ownClient is the client the session runs in.
func ownClient() (own, other string) {
	switch name := os.Getenv(work.Client); name {
	case "codex":
		return name, "claude"
	case "", "claude":
		return "claude", "codex"
	default:
		return name, ""
	}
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
		if other == "" {
			return []string{"claude", "codex"}
		}
		return []string{own, other}
	}
	if other == "" {
		return []string{own}
	}
	if _, err := exec.LookPath(other); deep && err == nil {
		return []string{own, other}
	}
	return []string{own}
}

// reviewAll runs each reviewer at once, each in its own copy. A defect one of them proves
// wins over the others' pass. It also returns what each of them did.
func (e session) reviewAll(turns []turn, change string, whole bool) (verdict, []Reviewed, error) {
	type result struct {
		v   verdict
		err error
	}
	deep := whole || deepReview(change)
	clients := reviewers(deep)
	results, each := make([]result, len(clients)), make([]Reviewed, len(clients))
	var wg sync.WaitGroup
	for i, client := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			model, effort := e.reviewChoice(client, deepReview(change))
			started := time.Now()
			v, cost, err := e.review(client, turns, change, model, effort, deep)
			results[i] = result{v, err}
			each[i] = Reviewed{Client: client, Model: strings.TrimSpace(model + " " + effort), Outcome: v.outcome(err), CostUSD: cost, Tokens: v.tokens, Seconds: time.Since(started).Seconds()}
		}()
	}
	wg.Wait()
	chosen := slices.IndexFunc(results, func(r result) bool { return r.err == nil && r.v.Verdict == "defect" })
	if chosen < 0 { // one that could not read the code says nothing about it
		chosen = slices.IndexFunc(results, func(r result) bool { return r.err == nil && r.v.looked })
	}
	if chosen < 0 {
		chosen = max(slices.IndexFunc(results, func(r result) bool { return r.err == nil }), 0)
	}
	r := results[chosen]
	for i, other := range results {
		if i == chosen {
			continue
		}
		r.v.left = errors.Join(r.v.left, other.v.left)
		r.v.decisions = append(r.v.decisions, other.v.decisions...)
		for _, n := range other.v.Notes {
			if !slices.Contains(r.v.Notes, n) {
				r.v.Notes = append(r.v.Notes, n)
			}
		}
	}
	return r.v, each, r.err
}

// outcome is the result as the records name it.
func (v verdict) outcome(err error) string {
	switch {
	case err != nil:
		return "error"
	case v.Verdict == "pass" && !v.looked: // a sandbox that denied everything is not a review
		return "unverified"
	}
	return v.Verdict
}

// record names every reviewer's model and adds up what they used.
func (e session) record(v verdict, each []Reviewed, started time.Time, err error) Record {
	r := Record{Session: e.Session, Tree: v.tree, Outcome: v.outcome(err), Reason: v.Reason, Notes: v.Notes, Decisions: v.decisions, Reviewers: each, Seconds: time.Since(started).Seconds(), At: time.Now()}
	if err != nil {
		r.Reason = err.Error()
	}
	if v.Verdict == "defect" {
		r.File, r.Command = v.File, v.Command
	}
	var models []string
	for _, one := range each {
		r.CostUSD += one.CostUSD
		r.Tokens += one.Tokens
		if len(each) > 1 {
			models = append(models, one.Client+" "+one.Model)
		} else {
			models = append(models, one.Model)
		}
	}
	r.Model = strings.Join(models, " + ")
	return r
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
	current, _ := ownClient()
	own, best := client == current, Best(nil)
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
