package tui

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func records(t *testing.T) string {
	home := t.TempDir()
	put(t, filepath.Join(home, "checks", "s1", "state.json"), `{"Turns":[{"User":"first"},{"User":"fix the\nlogin bug"}],"Done":false}`)
	put(t, filepath.Join(home, "checks", "s1", "root"), "/src/shop\n")
	put(t, filepath.Join(home, "checks", "s2", "state.json"), `{"Turns":[{"User":"old"}],"Done":true}`)
	put(t, filepath.Join(home, "checks", "checks.jsonl"), `{"session":"s3","outcome":"pass","reason":"codex","cost_usd":0,"tokens":41600,"seconds":20}`+"\n"+
		`{"session":"s1","outcome":"pass","reason":"fine","cost_usd":0.25,"seconds":40}`+"\n"+
		`{"session":"s1","outcome":"defect","reason":"refund rounds down","cost_usd":0.5,"seconds":60}`+"\n")
	put(t, filepath.Join(home, "work", "shop-0123456789ab", "work.json"), `{"goal":"Refunds in cents","check":"go test ./...","branch":"feat/refunds",
		"tasks":[{"id":1,"title":"Round refunds","status":"done"},{"id":2,"title":"Show refunds","status":"open"}]}`)
	put(t, filepath.Join(home, "checks", "s3", "state.json"), `{"Turns":[{"User":"idle"}],"Done":true}`)
	put(t, filepath.Join(home, "checks", "s3", "root"), "/src/shop\n")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(home, "checks", "s3", "state.json"), old, old); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestRecordsAreRead(t *testing.T) {
	home := records(t)
	projects, err := Works(home)
	if err != nil || len(projects) != 1 || projects[0].Name != "shop" || projects[0].Done() != 1 {
		t.Errorf("Works = %+v, %v", projects, err)
	}
	checks, err := Checks(home)
	if err != nil || len(checks) != 3 || checks[0].Outcome != "defect" {
		t.Errorf("Checks = %+v, %v; want newest first", checks, err)
	}
}

func TestNoRecordsIsNotAnError(t *testing.T) {
	m := New(t.TempDir(), Actions{})
	if v := press(m, "1").View(); m.message != "" || !strings.Contains(v, "No tracked work") {
		t.Errorf("message %q, view:\n%s", m.message, v)
	}
}

func press(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		case "ctrl+u":
			msg = tea.KeyMsg{Type: tea.KeyCtrlU}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m, _ = m.Update(msg)
	}
	return m
}

func TestTabsShowTheRecords(t *testing.T) {
	m := press(New(records(t), Actions{}), "1")
	if v := m.View(); !strings.Contains(v, "1/2") || !strings.Contains(v, "Refunds in cents") {
		t.Errorf("work view:\n%s", v)
	}
	m = press(m, "enter")
	if v := m.View(); !strings.Contains(v, "Round refunds") || !strings.Contains(v, "go test ./...") {
		t.Errorf("tasks view:\n%s", v)
	}
	m = press(m, "2")
	if v := m.View(); !strings.Contains(v, "3 checks") || !strings.Contains(v, "1 sent back") || !strings.Contains(v, "$0.75 + 42k tok") || !strings.Contains(v, "42k tok ") || !strings.Contains(v, "refund rounds down") {
		t.Errorf("checks view:\n%s", v)
	}
}

// to moves the cursor to a setting, inside its section of the settings screen.
func to(name string) []string {
	i := slices.IndexFunc(settings.Known, func(s settings.Setting) bool { return s.Name == name })
	keys := []string{"3"}
	for range slices.Index(settings.Groups, settings.Known[i].Group) {
		keys = append(keys, "down")
	}
	keys = append(keys, "enter")
	for _, s := range settings.Known[:i] {
		if s.Group == settings.Known[i].Group {
			keys = append(keys, "down")
		}
	}
	return keys
}

// A setting offers its values to choose from, and Other opens the text only where any value works.
func TestASettingOffersItsValues(t *testing.T) {
	home := t.TempDir()
	m := press(New(home, Actions{}), append(to("STACKRUDDER_REVIEW_MODEL"), "enter")...)
	v := m.View()
	for _, want := range []string{"(*) Default", "( ) haiku", "( ) opus", "Other…", "enter choose"} {
		if !strings.Contains(v, want) {
			t.Fatalf("no %q in the picker:\n%s", want, v)
		}
	}
	m = press(m, "down", "down", "enter") // sonnet
	if values, _ := settings.Load(home); values["STACKRUDDER_REVIEW_MODEL"] != "sonnet" {
		t.Fatalf("saved %v", values)
	}
	if v := m.View(); !strings.Contains(v, "Saved") || strings.Contains(v, "Other…") {
		t.Errorf("the picker stayed open:\n%s", v)
	}
	// Other takes a value the list does not have, such as a Codex model.
	m = press(m, "enter", "down", "down", "down", "down", "enter", "ctrl+u", "g", "p", "t", "enter")
	if values, _ := settings.Load(home); values["STACKRUDDER_REVIEW_MODEL"] != "gpt" {
		t.Fatalf("saved %v", values)
	}
	if v := press(m, "enter").View(); !strings.Contains(v, "(*) gpt") {
		t.Errorf("a value of one's own is not shown as chosen:\n%s", v)
	}
	// The picker opens on the current value; Default removes it, and esc leaves without saving.
	press(m, "enter", "up", "up", "up", "up", "enter")
	if values, _ := settings.Load(home); len(values) != 0 {
		t.Errorf("default kept %v", values)
	}
	press(m, "enter", "down", "esc")
	if values, _ := settings.Load(home); len(values) != 0 {
		t.Errorf("esc saved %v", values)
	}
	// A setting with fixed values has no Other.
	if v := press(New(home, Actions{}), append(to("STACKRUDDER_CHECK"), "enter")...).View(); strings.Contains(v, "Other…") || !strings.Contains(v, "( ) always") {
		t.Errorf("check picker:\n%s", v)
	}
	// A setting that takes any path goes straight to the text.
	m = press(New(home, Actions{}), append(to("STACKRUDDER_RISK_PATHS"), "enter", "a", "/", "*", "enter")...)
	if values, _ := settings.Load(home); values["STACKRUDDER_RISK_PATHS"] != "a/*" {
		t.Errorf("saved %v", values)
	}
}

// A list of servers is ticked one by one from the ones the user has.
func TestServersAreTicked(t *testing.T) {
	home := t.TempDir()
	a := Actions{Servers: func() []string { return []string{"codegraph", "engram", "sentry"} }}
	m := press(New(home, a), append(to("STACKRUDDER_MCP"), "enter")...)
	if v := m.View(); !strings.Contains(v, "[ ] sentry") || !strings.Contains(v, "[ ] all") {
		t.Fatalf("view:\n%s", v)
	}
	press(m, "down", " ", "down", " ", "enter") // the rows are all, codegraph, engram, sentry
	if values, _ := settings.Load(home); values["STACKRUDDER_MCP"] != "codegraph,engram" {
		t.Fatalf("saved %v", values)
	}
	if v := press(New(home, a), append(to("STACKRUDDER_MCP"), "enter")...).View(); !strings.Contains(v, "[x] engram") || !strings.Contains(v, "[ ] sentry") {
		t.Errorf("ticks not kept:\n%s", v)
	}
}

func TestUninstallAsks(t *testing.T) {
	calls := 0
	a := Actions{Install: func(bool, io.Writer) error { return nil }, Uninstall: func(io.Writer) error { calls++; return nil }}
	m := press(New(t.TempDir(), a), "4", "down", "down", "enter")
	if !strings.Contains(m.View(), "Remove the links") {
		t.Fatalf("view:\n%s", m.View())
	}
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter did not start the uninstall")
	}
	m, _ = m.Update(cmd())
	if calls != 1 {
		t.Errorf("uninstall ran %d times", calls)
	}
	if m, cmd = press(m, "enter").Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}); cmd != nil || calls != 1 || !strings.Contains(m.View(), "Nothing was removed") {
		t.Errorf("another key should cancel: %d calls\n%s", calls, m.View())
	}
}

func TestChecksTellWhenTheCodeChanged(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	put(t, filepath.Join(repo, "a.go"), "package a\n")
	tree, err := snapshot.Current(repo)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(home, "checks", "checks.jsonl"), `{"outcome":"pass","root":"`+filepath.ToSlash(repo)+`","tree":"`+tree+`"}`+"\n")
	checks, err := Checks(home)
	if err != nil || MarkChanged(checks)[0].Changed {
		t.Fatalf("unchanged code reads as changed: %+v %v", checks, err)
	}
	put(t, filepath.Join(repo, "a.go"), "package a // later\n")
	if !MarkChanged(checks)[0].Changed {
		t.Fatalf("a later change went unseen: %+v", checks)
	}
	t.Chdir(repo) // a reviewed pull request is not this checkout
	if MarkChanged([]finish.Record{{Tree: tree, Session: "pull-x"}})[0].Changed {
		t.Error("a pull request reads as changed")
	}
	// The interface shows the checks at once and marks them when the trees are read.
	m := press(New(home, Actions{}), "2").(Model)
	if v := m.View(); strings.Contains(v, "[code changed since]") || !strings.Contains(v, "1 checks") {
		t.Errorf("checks view before the trees are read:\n%s", v)
	}
	next, _ := m.Update(m.markChanged()())
	if v := next.View(); !strings.Contains(v, "[code changed since]") {
		t.Errorf("checks view:\n%s", v)
	}
}

// A setting with a few allowed values steps through them, and p saves it for this project only.
func TestAProjectKeepsItsOwn(t *testing.T) {
	home, root := t.TempDir(), "/src/shop"
	m := press(New(home, Actions{Project: root}), append(to("STACKRUDDER_CHECK"), "enter", "down", "enter")...)
	if values, _ := settings.Load(home); values["STACKRUDDER_CHECK"] != "auto" {
		t.Fatalf("saved %v", values)
	}
	m = press(m, "p", "enter", "down", "down", "enter")
	own, _ := settings.Project(home, root)
	if values, _ := settings.Load(home); own["STACKRUDDER_CHECK"] != "always" || values["STACKRUDDER_CHECK"] != "auto" {
		t.Errorf("project %v, all %v", own, values)
	}
	if v := m.View(); !strings.Contains(v, "shop") || !strings.Contains(v, "all projects: auto") {
		t.Errorf("view:\n%s", v)
	}
}

// A component goes on or off with enter, in the background, and the list is read again after.
func TestAComponentIsSwitched(t *testing.T) {
	var switched []string
	a := Actions{
		Status: func() []string { return nil },
		Components: func() []Component {
			return []Component{{Name: "server engram", Help: "memory", On: len(switched) == 0}}
		},
		Toggle: func(name string, on bool, out io.Writer) error {
			switched = append(switched, name+" "+strconv.FormatBool(on))
			return nil
		},
	}
	m, _ := New(t.TempDir(), a).Update(componentsMsg(a.Components()))
	m = press(m, "4", "down", "down", "down")
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); !strings.Contains(v, "✓ server engram") || !strings.Contains(v, "Removing server engram") || cmd == nil {
		t.Fatalf("view:\n%s", v)
	}
	m, reload := m.Update(cmd())
	if !slices.Equal(switched, []string{"server engram false"}) || reload == nil {
		t.Fatalf("switched %v", switched)
	}
	for _, msg := range reload().(tea.BatchMsg) {
		if got, ok := msg().(componentsMsg); ok {
			m, _ = m.Update(got)
		}
	}
	if v := m.View(); !strings.Contains(v, "✗ server engram") {
		t.Errorf("not read again:\n%s", v)
	}
}

// Default says what it does, and a fixed value what it means.
func TestDefaultsSayWhatTheyDo(t *testing.T) {
	home := t.TempDir()
	if v := press(New(home, Actions{}), to("STACKRUDDER_WORK_DAYS")...).View(); !strings.Contains(v, "Ended work kept") || !strings.Contains(v, "30 days") {
		t.Errorf("list:\n%s", v)
	}
	v := press(New(home, Actions{}), append(to("STACKRUDDER_CHECK"), "enter")...).View()
	for _, want := range []string{"Default: ask you before a risky change is checked", "auto: check a risky change without asking"} {
		if !strings.Contains(v, want) {
			t.Errorf("no %q in the picker:\n%s", want, v)
		}
	}
}

// Enter on a check shows all it found, and the screen sums what the last week cost.
func TestACheckOpens(t *testing.T) {
	home := t.TempDir()
	recent, old := time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(-9*24*time.Hour).Format(time.RFC3339)
	put(t, filepath.Join(home, "checks", "checks.jsonl"),
		`{"outcome":"pass","reason":"fine","cost_usd":2,"seconds":10,"at":"`+old+`"}`+"\n"+
			`{"outcome":"defect","reason":"refund rounds down for amounts under one cent","notes":["Pre-existing: unclear name"],"decisions":["rate.go: two copies of the rate"],"cost_usd":0.5,"seconds":60,"model":"sonnet low","root":"/src/shop","file":"refund_stackrudder_proof_test.go","command":"go test -run TestRefund .","at":"`+recent+`"}`+"\n")
	m := press(New(home, Actions{}), "2")
	if v := m.View(); !strings.Contains(v, "last 7 days $0.50") {
		t.Errorf("checks view:\n%s", v)
	}
	v := press(m, "enter").View()
	for _, want := range []string{"refund rounds down for amounts under one cent", "Pre-existing: unclear name", "rate.go: two copies of the rate", "refund_stackrudder_proof_test.go", "go test -run TestRefund .", "sonnet low", "shop"} {
		if !strings.Contains(v, want) {
			t.Errorf("no %q in the check:\n%s", want, v)
		}
	}
}

func TestTheFirstRunGuides(t *testing.T) {
	home := t.TempDir()
	m := tea.Model(New(home, Actions{FirstRun: !settings.Saved(home)}))
	if v := m.View(); !strings.Contains(v, "First run 1/3") || !strings.Contains(v, "Install the links") {
		t.Fatalf("the guide does not open on the components:\n%s", v)
	}
	if v := press(m, "n").View(); !strings.Contains(v, "First run 2/3") || !strings.Contains(v, "When it runs") {
		t.Fatalf("n does not offer when checks run:\n%s", v)
	}
	m = press(m, "n", "down", "enter") // the first value after the default
	if v := m.View(); !strings.Contains(v, "First run 3/3") || !strings.Contains(v, "Who reviews") {
		t.Fatalf("choosing does not go on to who reviews:\n%s", v)
	}
	m = press(m, "esc") // keeps the default
	if v := m.View(); strings.Contains(v, "First run") || !strings.Contains(v, "Set up.") {
		t.Fatalf("the guide does not end at home:\n%s", v)
	}
	values, _ := settings.Load(home)
	i := slices.IndexFunc(settings.Known, func(s settings.Setting) bool { return s.Name == "STACKRUDDER_CHECK" })
	if want := settings.Known[i].Choices[0]; values["STACKRUDDER_CHECK"] != want || values["STACKRUDDER_REVIEWER"] != "" {
		t.Errorf("saved %v, want check %q only", values, want)
	}
	if !settings.Saved(home) || strings.Contains(New(home, Actions{FirstRun: !settings.Saved(home)}).View(), "First run") {
		t.Error("the guide opens again")
	}
}

func TestSkillsAndSectionsAreTicked(t *testing.T) {
	home := t.TempDir()
	a := Actions{Skills: func() []string { return []string{"mine", "theirs"} }, Servers: func() []string { return []string{"engram"} }}
	m := press(New(home, a), append(to("STACKRUDDER_SKILLS_OFF"), "enter", "down", " ", "enter")...)
	if values, _ := settings.Load(home); values["STACKRUDDER_SKILLS_OFF"] != "theirs" {
		t.Errorf("saved %v:\n%s", values, m.View())
	}
	v := press(New(home, a), append(to("STACKRUDDER_SECTIONS_OFF"), "enter")...).View()
	if !strings.Contains(v, "[ ] memory") || !strings.Contains(v, "long work: no tracked work") || strings.Contains(v, "engram") {
		t.Errorf("the sections are not offered:\n%s", v)
	}
}

func TestUnknownComponentCannotBeToggled(t *testing.T) {
	a := Actions{Toggle: func(string, bool, io.Writer) error { t.Fatal("toggled an unknown component"); return nil }}
	m, _ := New(t.TempDir(), a).Update(componentsMsg{{Name: "server engram", Help: "? codex", Unknown: true}})
	m = press(m, "4", "down", "down", "down")
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); cmd != nil || !strings.Contains(v, "? server engram") {
		t.Fatalf("expected disabled component: %s", v)
	}
}
