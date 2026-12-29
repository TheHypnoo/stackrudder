// Package tui is StackRudder's terminal interface: what the sessions did, and its setup.
package tui

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

// Actions are the setup commands, which live with the program's other commands.
type Actions struct {
	Install   func(servers bool, out io.Writer) error
	Uninstall func(out io.Writer) error
	Status    func() []string // links and servers; slow, so it runs in the background
	Project   string          // the checkout the interface started in, empty outside one
	// Components lists what install can add; Toggle adds or removes one of them.
	Components func() []Component
	Toggle     func(name string, on bool, out io.Writer) error
	Servers    func() []string // the MCP servers a setting that lists them offers
}

// Component is one part that install adds, such as a link or an MCP server.
type Component struct {
	Name, Help string
	On         bool
}

// Run shows the interface until the user quits.
func Run(home string, a Actions) error {
	_, err := tea.NewProgram(New(home, a), tea.WithAltScreen()).Run()
	return err
}

var tabs = []string{"Sessions", "Work", "Checks", "Setup"}

const (
	sessionsTab = iota
	workTab
	checksTab
	setupTab
)

// Model is the interface's state.
type Model struct {
	home     string
	actions  Actions
	tab      int
	cursor   [4]int
	open     bool // the selected work shows its tasks
	sessions []Session
	projects []Project
	checks   []finish.Record
	values   map[string]string
	own      map[string]string // the values of Actions.Project
	// components come first in the Setup tab, then the settings.
	components []Component
	project    bool // settings are edited for that project only
	status     []string
	busy       string // the setup command that runs
	message    string
	confirm    bool // u was pressed once
	editing    bool
	picking    bool            // the values of the setting under the cursor are offered
	pick       int             // the value under the picker's cursor
	ticked     map[string]bool // the servers ticked in a list setting
	input      string
	width      int
	height     int
}

type statusMsg []string

type componentsMsg []Component

// changedMsg holds the checks once their checkouts were read.
type changedMsg []finish.Record

type doneMsg struct {
	output string
	err    error
}

// New reads the records once; r reads them again.
func New(home string, a Actions) Model {
	m := Model{home: home, actions: a, width: 100, height: 30}
	m.reload()
	return m
}

func (m *Model) reload() {
	var errs []string
	var err error
	if m.sessions, err = Sessions(m.home); err != nil {
		errs = append(errs, err.Error())
	}
	if m.projects, err = Works(m.home); err != nil {
		errs = append(errs, err.Error())
	}
	if m.checks, err = Checks(m.home); err != nil {
		errs = append(errs, err.Error())
	}
	if m.values, err = settings.Load(m.home); err != nil {
		errs = append(errs, err.Error())
		m.values = map[string]string{}
	}
	if m.own, err = settings.Project(m.home, m.actions.Project); err != nil {
		errs = append(errs, err.Error())
		m.own = map[string]string{}
	}
	if len(errs) > 0 {
		m.message = strings.Join(errs, "; ")
	}
}

func (m Model) loadStatus() tea.Cmd {
	if m.actions.Status == nil {
		return nil
	}
	status := func() tea.Msg { return statusMsg(m.actions.Status()) }
	if m.actions.Components == nil {
		return status
	}
	return tea.Batch(status, func() tea.Msg { return componentsMsg(m.actions.Components()) })
}

// markChanged reads the checkouts of the checks in the background.
func (m Model) markChanged() tea.Cmd {
	checks := m.checks
	return func() tea.Msg { return changedMsg(MarkChanged(checks)) }
}

func (m Model) Init() tea.Cmd { return tea.Batch(m.loadStatus(), m.markChanged()) }

func (m Model) rows() int {
	switch m.tab {
	case sessionsTab:
		return len(m.sessions)
	case workTab:
		return len(m.projects)
	case checksTab:
		return len(m.checks)
	}
	return len(m.components) + len(settings.Known)
}

// setting is the one under the cursor of the Setup tab, if a setting is there.
func (m Model) setting() (settings.Setting, bool) {
	i := m.cursor[setupTab] - len(m.components)
	if i < 0 || i >= len(settings.Known) {
		return settings.Setting{}, false
	}
	return settings.Known[i], true
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case statusMsg:
		m.status = msg
	case componentsMsg:
		m.components = msg
	case changedMsg:
		if len(msg) == len(m.checks) { // r may have read newer records meanwhile
			m.checks = msg
		}
	case doneMsg:
		m.busy, m.message = "", strings.TrimSpace(msg.output)
		if msg.err != nil {
			m.message = "Error: " + msg.err.Error()
		}
		return m, m.loadStatus()
	case tea.KeyMsg:
		if m.editing {
			return m.edit(msg)
		}
		if m.picking {
			return m.choose(msg)
		}
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k != "u" {
		m.confirm = false
	}
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab", "right", "l":
		m.tab, m.open = (m.tab+1)%len(tabs), false
	case "shift+tab", "left", "h":
		m.tab, m.open = (m.tab+len(tabs)-1)%len(tabs), false
	case "1", "2", "3", "4":
		m.tab, m.open = int(k[0]-'1'), false
	case "down", "j":
		if m.cursor[m.tab] < m.rows()-1 {
			m.cursor[m.tab]++
		}
	case "up", "k":
		if m.cursor[m.tab] > 0 {
			m.cursor[m.tab]--
		}
	case "esc":
		m.open = false
	case "r":
		m.message = ""
		m.reload()
		return m, tea.Batch(m.loadStatus(), m.markChanged())
	case "enter":
		switch m.tab {
		case workTab:
			m.open = !m.open && len(m.projects) > 0
		case setupTab:
			s, ok := m.setting()
			if !ok {
				if m.busy == "" && m.actions.Toggle != nil && m.cursor[setupTab] < len(m.components) {
					return m.switchComponent(m.components[m.cursor[setupTab]])
				}
				break
			}
			if s.Text {
				m.editing, m.input = true, m.shown()[s.Name]
				break
			}
			m.picking, m.pick, m.ticked = true, 0, map[string]bool{}
			current := m.shown()[s.Name]
			for _, name := range strings.Split(current, ",") {
				m.ticked[strings.TrimSpace(name)] = current != ""
			}
			if i := slices.Index(m.options(s), current); i >= 0 && !s.List {
				m.pick = i
			}
		}
	case "p":
		if m.tab == setupTab && m.actions.Project != "" {
			m.project = !m.project
		}
	case "i", "s", "u":
		if m.tab != setupTab || m.busy != "" || m.actions.Install == nil {
			break
		}
		if k == "u" && !m.confirm {
			m.confirm, m.message = true, "Press u again to remove the links and the servers that install added."
			break
		}
		m.confirm = false
		return m.run(k)
	}
	return m, nil
}

func (m Model) run(k string) (tea.Model, tea.Cmd) {
	a := m.actions
	m.busy = map[string]string{"i": "Installing the links", "s": "Installing the links and the servers", "u": "Uninstalling"}[k]
	return m, func() tea.Msg {
		var out bytes.Buffer
		var err error
		if k == "u" {
			err = a.Uninstall(&out)
		} else {
			err = a.Install(k == "s", &out)
		}
		return doneMsg{out.String(), err}
	}
}

// switchComponent turns one component on or off in the background, then reads them again.
func (m Model) switchComponent(c Component) (tea.Model, tea.Cmd) {
	verb := "Adding "
	if c.On {
		verb = "Removing "
	}
	m.busy = verb + c.Name
	toggle := m.actions.Toggle
	return m, func() tea.Msg {
		var out bytes.Buffer
		err := toggle(c.Name, !c.On, &out)
		return doneMsg{out.String(), err}
	}
}

// shown holds the values of the scope being edited.
func (m Model) shown() map[string]string {
	if m.project {
		return m.own
	}
	return m.values
}

// store saves one value for the scope being edited; empty means the default.
func (m Model) store(name, value string) Model {
	values := maps.Clone(m.shown())
	values[name] = value
	var err error
	if m.project {
		err = settings.SaveProject(m.home, m.actions.Project, name, value)
	} else {
		err = settings.Save(m.home, values)
	}
	if err != nil {
		m.message = "Error: " + err.Error()
		return m
	}
	if m.project {
		m.own = values
	} else {
		m.values = values
	}
	m.message = "Saved. New sessions use it."
	return m
}

// other is the picker's row that opens the text.
const other = "Other…"

// options are the picker's rows: for a list the servers to tick, otherwise the default
// first, then the allowed or usual values, the user's own value, and other.
func (m Model) options(s settings.Setting) []string {
	var values []string
	if s.List {
		if slices.Contains(s.Examples, "all") {
			values = append(values, "all")
		}
		var names []string
		if m.actions.Servers != nil {
			names = m.actions.Servers()
		}
		for _, name := range strings.Split(m.shown()[s.Name], ",") {
			names = append(names, strings.TrimSpace(name))
		}
		slices.Sort(names)
		for _, name := range slices.Compact(names) {
			if name != "" && name != "all" {
				values = append(values, name)
			}
		}
		return values
	}
	values = append([]string{""}, s.Examples...)
	if len(s.Choices) > 0 {
		values = append([]string{""}, s.Choices...)
	}
	if own := m.shown()[s.Name]; !slices.Contains(values, own) {
		values = append(values, own)
	}
	if len(s.Choices) == 0 {
		values = append(values, other)
	}
	return values
}

// choose handles a key while the picker is open.
func (m Model) choose(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s, _ := m.setting()
	options := m.options(s)
	switch msg.String() {
	case "esc", "q":
		m.picking = false
	case "down", "j":
		m.pick = min(m.pick+1, len(options)-1)
	case "up", "k":
		m.pick = max(m.pick-1, 0)
	case " ", "space":
		if s.List && len(options) > 0 {
			m.ticked[options[m.pick]] = !m.ticked[options[m.pick]]
		}
	case "enter":
		m.picking = false
		switch {
		case s.List:
			var names []string
			for _, name := range options {
				if m.ticked[name] {
					names = append(names, name)
				}
			}
			m = m.store(s.Name, strings.Join(names, ","))
		case options[m.pick] == other:
			m.editing, m.input = true, m.shown()[s.Name]
		default:
			m = m.store(s.Name, options[m.pick])
		}
	}
	return m, nil
}

// pickerView shows the values of the setting under the cursor.
func (m Model) pickerView() []string {
	s, _ := m.setting()
	lines := []string{chosen.Render(s.Name), dim.Render(s.Help), ""}
	for i, value := range m.options(s) {
		mark, label := "( ) ", value
		switch {
		case s.List && m.ticked[value]:
			mark = green.Render("[x]") + " "
		case s.List:
			mark = "[ ] "
		case value == other:
			mark = "    "
		case value == m.shown()[s.Name]:
			mark = green.Render("(*)") + " "
		}
		switch {
		case value == "" && s.Default != "":
			label = "Default: " + s.Default
		case value == "":
			label = "Default"
		case s.Means[value] != "":
			label = value + ": " + s.Means[value]
		}
		if i == m.pick {
			lines = append(lines, chosen.Render("▸ ")+mark+chosen.Render(label))
		} else {
			lines = append(lines, "  "+mark+label)
		}
	}
	if s.List && len(m.options(s)) == 0 {
		lines = append(lines, dim.Render("  No MCP servers found for Claude here."))
	}
	return lines
}

func (m Model) edit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.editing = false
	case tea.KeyEnter:
		m.editing = false
		if s, ok := m.setting(); ok {
			m = m.store(s.Name, strings.TrimSpace(m.input))
		}
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyCtrlU:
		m.input = ""
	case tea.KeyRunes, tea.KeySpace:
		m.input += string(msg.Runes)
	}
	return m, nil
}

var (
	accent  = lipgloss.Color("#7D56F4")
	title   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(accent).Padding(0, 1)
	active  = lipgloss.NewStyle().Bold(true).Foreground(accent).Underline(true)
	dim     = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	chosen  = lipgloss.NewStyle().Bold(true)
	green   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	red     = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	yellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	outcome = map[string]lipgloss.Style{"pass": green, "defect": red, "unproven": yellow, "error": dim, "fixed": green, "not fixed": red, "left as is": yellow, "unverified": yellow}
)

func (m Model) View() string {
	var b strings.Builder
	b.WriteString(title.Render("StackRudder"))
	for i, t := range tabs {
		label := fmt.Sprintf("%d %s", i+1, t)
		if i == m.tab {
			b.WriteString("  " + active.Render(label))
		} else {
			b.WriteString("  " + dim.Render(label))
		}
	}
	b.WriteString("\n\n")
	var body []string
	switch m.tab {
	case sessionsTab:
		body = m.sessionView()
	case workTab:
		body = m.workView()
	case checksTab:
		body = m.checkView()
	case setupTab:
		body = m.setupView()
		if m.picking {
			body = m.pickerView()
		}
	}
	room := max(m.height-6, 5)
	at := m.cursor[m.tab]
	if m.picking {
		at = m.pick + 3 // below the picker's name, help and blank line
	}
	if len(body) > room { // keep the selected row in view
		start := min(max(at-room/2, 0), len(body)-room)
		body = body[start : start+room]
	}
	b.WriteString(strings.Join(body, "\n"))
	if m.message != "" {
		b.WriteString("\n\n" + yellow.Render(cut(m.message, m.width*3)))
	}
	help := "←/→ tabs • ↑/↓ move • r reload • q quit"
	switch {
	case m.picking && m.listing():
		help = "↑/↓ move • space tick • enter save • esc back • nothing ticked means the default"
	case m.picking:
		help = "↑/↓ move • enter choose • esc back"
	case m.editing:
		help = "enter save • esc cancel • ctrl+u clear • an empty value means the default"
	case m.tab == workTab:
		help = "enter tasks • " + help
	case m.tab == setupTab && m.actions.Project != "":
		help = "enter change • p this project or all • i install • s install with servers • u uninstall • " + help
	case m.tab == setupTab:
		help = "enter change • i install • s install with servers • u uninstall • " + help
	}
	b.WriteString("\n\n" + dim.Render(help))
	return b.String()
}

func (m Model) row(i int, text string) string {
	if i == m.cursor[m.tab] {
		return chosen.Render("▸ " + cut(text, m.width-2))
	}
	return "  " + cut(text, m.width-2)
}

func (m Model) sessionView() []string {
	if len(m.sessions) == 0 {
		return []string{dim.Render("No sessions yet. Start one with claude or codex inside a Git project.")}
	}
	var lines []string
	for i, s := range m.sessions {
		mark, where := dim.Render("·"), "ended"
		if s.Root != "" {
			mark, where = green.Render("○"), base(s.Root)
			if s.Working {
				mark = green.Render("●")
			}
		}
		lines = append(lines, mark+m.row(i, fmt.Sprintf("%-8s %-18s %3d turns  %s", ago(s.Last), cut(where, 18), s.Turns, oneLine(s.Request))))
	}
	return lines
}

func (m Model) workView() []string {
	if len(m.projects) == 0 {
		return []string{dim.Render("No tracked work. Agents track it for changes that take several steps.")}
	}
	if m.open {
		p := m.projects[m.cursor[workTab]]
		lines := []string{chosen.Render(p.Name) + dim.Render("  "+p.Branch), p.Goal, dim.Render("Check: " + p.Check), ""}
		for _, t := range p.Tasks {
			box := map[string]string{work.Done: green.Render("[x]"), work.Dropped: dim.Render("[-]")}[t.Status]
			if box == "" {
				box = "[ ]"
			}
			line := fmt.Sprintf("%s %d. %s", box, t.ID, t.Title)
			if t.Note != "" {
				line += dim.Render("  " + oneLine(t.Note))
			}
			lines = append(lines, cut(line, m.width+20))
		}
		return lines
	}
	var lines []string
	for i, p := range m.projects {
		state := fmt.Sprintf("%d/%d", p.Done(), len(p.Tasks))
		lines = append(lines, m.row(i, fmt.Sprintf("%-8s %-18s %-6s %s", ago(p.Touched), cut(p.Name, 18), state, oneLine(p.Goal))))
	}
	return lines
}

func (m Model) checkView() []string {
	if len(m.checks) == 0 {
		return []string{dim.Render("No final checks yet. They run when you accept the check of a risky change.")}
	}
	count := map[string]int{}
	cost, tokens := 0.0, 0
	for _, r := range m.checks {
		count[r.Outcome]++
		cost += r.CostUSD
		tokens += r.Tokens
	}
	spent := fmt.Sprintf("$%.2f", cost)
	if tokens > 0 {
		spent += fmt.Sprintf(" + %dk tok", (tokens+500)/1_000)
	}
	lines := []string{fmt.Sprintf("%d checks  %s  %s  %s  %s  %s", len(m.checks),
		green.Render(fmt.Sprintf("%d passed", count["pass"])), red.Render(fmt.Sprintf("%d sent back", count["defect"])),
		yellow.Render(fmt.Sprintf("%d unproven", count["unproven"])), dim.Render(fmt.Sprintf("%d failed to run", count["error"])), spent), ""}
	for i, r := range m.checks {
		spent := fmt.Sprintf("$%.3f", r.CostUSD)
		if r.CostUSD == 0 && r.Tokens > 0 {
			spent = fmt.Sprintf("%dk tok", (r.Tokens+500)/1_000)
		}
		reason := oneLine(r.Reason)
		if r.Changed {
			reason = "[code changed since] " + reason
		}
		lines = append(lines, outcome[r.Outcome].Render(fmt.Sprintf("%-9s", r.Outcome))+m.row(i, fmt.Sprintf("%-8s %4.0fs  %s", spent, r.Seconds, reason)))
	}
	return lines
}

func (m Model) setupView() []string {
	lines := []string{chosen.Render("Installation")}
	switch {
	case m.busy != "":
		lines = append(lines, yellow.Render(m.busy+"…"))
	case m.status == nil:
		lines = append(lines, dim.Render("Checking the links and servers…"))
	default:
		lines = append(lines, m.status...)
	}
	if len(m.components) > 0 {
		lines = append(lines, "", chosen.Render("Components")+dim.Render("  enter adds or removes one; removing leaves what you added yourself"))
	}
	for i, c := range m.components {
		mark := red.Render("✗")
		if c.On {
			mark = green.Render("✓")
		}
		lines = append(lines, m.row(i, mark+" "+c.Name))
		if i == m.cursor[setupTab] {
			lines = append(lines, dim.Render("    "+c.Help))
		}
	}
	scope := "for all projects"
	if m.project {
		scope = "for " + base(m.actions.Project) + " only, over the ones for all projects"
	}
	lines = append(lines, "", chosen.Render("Settings "+scope)+dim.Render("  a variable set in the shell wins over these"))
	for j, s := range settings.Known {
		i := len(m.components) + j
		value := m.shown()[s.Name]
		switch {
		case m.editing && i == m.cursor[setupTab]:
			value = m.input + "▏"
		case value == "" && m.project && m.values[s.Name] != "":
			value = dim.Render("all projects: " + m.values[s.Name])
		case value == "" && s.Default != "":
			value = dim.Render("default: " + s.Default)
		case value == "":
			value = dim.Render("default")
		case m.project && m.values[s.Name] != "":
			value += dim.Render("  all projects: " + m.values[s.Name])
		}
		lines = append(lines, m.row(i, fmt.Sprintf("%-27s %s", s.Name, value)))
		if i == m.cursor[setupTab] {
			allowed := "for example " + strings.Join(s.Examples, ", ")
			if len(s.Choices) > 0 {
				allowed = "enter steps through " + strings.Join(s.Choices, ", ") + " and the default"
			}
			lines = append(lines, dim.Render("    "+s.Help+"; "+allowed))
		}
	}
	return lines
}

func cut(s string, n int) string {
	r := []rune(s)
	if n < 1 || len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func base(root string) string {
	if i := strings.LastIndexByte(root, '/'); i >= 0 {
		return root[i+1:]
	}
	return root
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

// listing tells whether the setting under the cursor lists servers.
func (m Model) listing() bool {
	s, ok := m.setting()
	return ok && s.List
}
