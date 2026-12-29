// Package tui is StackRudder's terminal interface: tracked work, checks, settings and setup.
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
	Skills     func() []string // the user's own skills, for the setting that lists them
	FirstRun   bool            // nothing was set yet, so the guide opens
}

// Component is one part that install adds, such as a link or an MCP server.
type Component struct {
	Name, Help  string
	On, Unknown bool
}

// Run shows the interface until the user quits.
func Run(home string, a Actions) error {
	_, err := tea.NewProgram(New(home, a), tea.WithAltScreen()).Run()
	return err
}

// The screens: home lists the others.
const (
	homeScreen = iota
	workScreen
	checksScreen
	settingsScreen
	installScreen
	quitRow
)

// menu is the home screen's rows, one per screen, with what each one shows.
var menu = [][2]string{
	{"Tracked work", "The goals and tasks kept for long requests"},
	{"Final checks", "What the independent checks found, and what they cost"},
	{"Settings", "When checks run, which models work, which servers load"},
	{"Install", "Add or remove StackRudder's links and MCP servers"},
	{"Quit", ""},
}

// installRows are the install screen's actions, above its components.
var installRows = [][2]string{
	{"Install the links", "claude and codex start through StackRudder"},
	{"Install the links and the MCP servers", "also engram, codegraph and context7, where missing"},
	{"Uninstall", "remove the links and the servers that install added"},
}

// Model is the interface's state.
type Model struct {
	home     string
	actions  Actions
	screen   int
	cursor   [6]int // the row of each screen; on settings, the section
	inGroup  bool   // a settings section is open
	inRow    int    // the setting under the cursor in that section
	open     bool   // the selected work shows its tasks, or the selected check all it found
	projects []Project
	checks   []finish.Record
	values   map[string]string
	own      map[string]string // the values of Actions.Project
	// components are what the install screen adds or removes.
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
	guide      int // the first run's step, from 1; 0 when it is not running
}

// guideSteps are the first run's screens: the components, then the settings that matter most.
var guideSteps = []string{"", "STACKRUDDER_CHECK", "STACKRUDDER_REVIEWER"}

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
	if a.FirstRun {
		m = m.guideTo(0)
	}
	return m
}

func (m *Model) reload() {
	var errs []string
	var err error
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
	switch m.screen {
	case homeScreen:
		return len(menu)
	case workScreen:
		return len(m.projects)
	case checksScreen:
		return len(m.checks)
	case settingsScreen:
		if m.inGroup {
			return len(m.group())
		}
		return len(settings.Groups)
	}
	return len(installRows) + len(m.components)
}

// group is the open settings section.
func (m Model) group() []settings.Setting {
	return slices.DeleteFunc(slices.Clone(settings.Known), func(s settings.Setting) bool {
		return s.Group != settings.Groups[m.cursor[settingsScreen]]
	})
}

// setting is the one under the cursor of an open settings section.
func (m Model) setting() (settings.Setting, bool) {
	if m.screen != settingsScreen || !m.inGroup {
		return settings.Setting{}, false
	}
	g := m.group()
	if m.inRow >= len(g) {
		return settings.Setting{}, false
	}
	return g[m.inRow], true
}

// at is the cursor of the current screen.
func (m *Model) at() *int {
	if m.screen == settingsScreen && m.inGroup {
		return &m.inRow
	}
	return &m.cursor[m.screen]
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
			next, cmd := m.choose(msg)
			if m := next.(Model); m.guide > 0 && !m.picking && !m.editing {
				return m.guideTo(m.guide), cmd // the value is chosen, or esc kept the default
			}
			return next, cmd
		}
		if m.guide > 0 && !m.confirm && (msg.String() == "n" || msg.String() == "esc") {
			return m.guideTo(map[string]int{"n": m.guide, "esc": len(guideSteps)}[msg.String()]), nil
		}
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.confirm { // the uninstall question
		m.confirm = false
		if k == "enter" || k == "y" {
			return m.run("u")
		}
		m.message = "Nothing was removed."
		return m, nil
	}
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "1", "2", "3", "4":
		m.screen, m.open, m.inGroup = int(k[0]-'0'), false, false
	case "down", "j":
		if at := m.at(); *at < m.rows()-1 {
			*at++
		}
	case "up", "k":
		if at := m.at(); *at > 0 {
			*at--
		}
	case "esc", "backspace", "left", "h":
		switch {
		case m.open:
			m.open = false
		case m.inGroup:
			m.inGroup = false
		default:
			m.screen = homeScreen
		}
	case "r":
		m.message = ""
		m.reload()
		return m, tea.Batch(m.loadStatus(), m.markChanged())
	case "p":
		if m.screen == settingsScreen && m.actions.Project != "" {
			m.project = !m.project
		}
	case "enter", "right", "l":
		return m.enter()
	}
	return m, nil
}

// enter opens what is under the cursor.
func (m Model) enter() (tea.Model, tea.Cmd) {
	switch m.screen {
	case homeScreen:
		if m.cursor[homeScreen]+1 == quitRow {
			return m, tea.Quit
		}
		m.screen = m.cursor[homeScreen] + 1
	case workScreen:
		m.open = !m.open && len(m.projects) > 0
	case checksScreen:
		m.open = !m.open && len(m.checks) > 0
	case settingsScreen:
		s, ok := m.setting()
		if !m.inGroup {
			m.inGroup, m.inRow = true, 0
			break
		}
		if !ok {
			break
		}
		if s.Text {
			m.editing, m.input = true, m.shown()[s.Name]
			break
		}
		m = m.openPicker(s)
	case installScreen:
		i := m.cursor[installScreen]
		switch {
		case m.busy != "":
		case i < len(installRows) && m.actions.Install == nil:
		case i == 2:
			m.confirm = true
		case i < len(installRows):
			return m.run([]string{"i", "s"}[i])
		case m.actions.Toggle != nil:
			return m.switchComponent(m.components[i-len(installRows)])
		}
	}
	return m, nil
}

// openPicker offers the values of s, with the cursor on the current one.
func (m Model) openPicker(s settings.Setting) Model {
	m.picking, m.pick, m.ticked = true, 0, map[string]bool{}
	current := m.shown()[s.Name]
	for _, name := range strings.Split(current, ",") {
		m.ticked[strings.TrimSpace(name)] = current != ""
	}
	if i := slices.Index(m.options(s), current); i >= 0 && !s.List {
		m.pick = i
	}
	return m
}

// guideTo shows the first run's step; past the last it saves the settings, so that the
// guide does not open again, and returns home.
func (m Model) guideTo(step int) Model {
	m.picking, m.editing, m.open = false, false, false
	if step >= len(guideSteps) {
		m.guide, m.screen, m.inGroup = 0, homeScreen, false
		if err := settings.Save(m.home, m.values); err != nil {
			m.message = "Error: " + err.Error()
		} else {
			m.message = "Set up. Change any of it in Settings."
		}
		return m
	}
	m.guide = step + 1
	if guideSteps[step] == "" {
		m.screen = installScreen
		return m
	}
	i := slices.IndexFunc(settings.Known, func(s settings.Setting) bool { return s.Name == guideSteps[step] })
	s := settings.Known[i]
	m.screen, m.inGroup, m.project = settingsScreen, true, false
	m.cursor[settingsScreen] = slices.Index(settings.Groups, s.Group)
	m.inRow = slices.IndexFunc(m.group(), func(g settings.Setting) bool { return g.Name == s.Name })
	return m.openPicker(s)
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
	if c.Unknown {
		m.message = "Cannot determine installation status. Check the client and press r to reload."
		return m, nil
	}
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

// options are the picker's rows: for a list the names to tick, otherwise the default
// first, then the allowed or usual values, the user's own value, and other.
func (m Model) options(s settings.Setting) []string {
	var values []string
	if s.List {
		if slices.Contains(s.Examples, "all") {
			values = append(values, "all")
		}
		var names []string
		switch {
		case len(s.Choices) > 0:
			names = slices.Clone(s.Choices)
		case s.Skills && m.actions.Skills != nil:
			names = m.actions.Skills()
		case !s.Skills && m.actions.Servers != nil:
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
	lines := []string{chosen.Render(s.Label), dim.Render(s.Help), ""}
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
		none := "  No MCP servers found for Claude here."
		if s.Skills {
			none = "  No skills of your own found in Claude's skills folder."
		}
		lines = append(lines, dim.Render(none))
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
	accent   = lipgloss.Color("#7D56F4")
	brand    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	heading  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C4A7E7"))
	frame    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(1, 2)
	selected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#E0DEF4")).Background(lipgloss.Color("#2A2540"))
	dim      = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	chosen   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#E0DEF4"))
	green    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	red      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	yellow   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	outcome  = map[string]lipgloss.Style{"pass": green, "defect": red, "unproven": yellow, "error": dim, "fixed": green, "not fixed": red, "left as is": yellow, "unverified": yellow}
)

func (m Model) View() string {
	if m.screen == homeScreen {
		return m.homeView()
	}
	name, about := menu[m.screen-1][0], menu[m.screen-1][1]
	var body []string
	switch m.screen {
	case workScreen:
		body = m.workView()
	case checksScreen:
		body = m.checkView()
	case settingsScreen:
		body = m.settingsView()
		if m.picking {
			body = m.pickerView()
		}
	case installScreen:
		body = m.installView()
	}
	if m.screen == settingsScreen && m.inGroup {
		name += " › " + settings.Groups[m.cursor[settingsScreen]]
	}
	room := max(m.height-12, 5) // the frame, the header and the help take the rest
	at := *m.at()
	if m.picking {
		at = m.pick + 3 // below the picker's name, help and blank line
	}
	if len(body) > room { // keep the selected row in view
		start := min(max(at-room/2, 0), len(body)-room)
		body = body[start : start+room]
	}
	if m.guide > 0 {
		name = fmt.Sprintf("First run %d/%d › %s", m.guide, len(guideSteps), name)
	}
	var b strings.Builder
	b.WriteString(brand.Render("▌StackRudder") + dim.Render("  ›  ") + heading.Render(name) + "\n")
	b.WriteString(dim.Render(" "+about) + "\n\n")
	b.WriteString(strings.Join(body, "\n"))
	if m.message != "" {
		b.WriteString("\n\n" + yellow.Render(cut(m.message, m.width*3)))
	}
	help := "↑/↓ move • esc back • r reload • q quit"
	switch {
	case m.confirm:
		help = "enter remove • any other key cancels"
	case m.guide > 0 && m.picking:
		help = "↑/↓ move • enter choose • esc keep it and go on"
	case m.guide > 0:
		help = "enter add or remove • n next • esc skip the rest • q quit"
	case m.picking && m.listing():
		help = "↑/↓ move • space tick • enter save • esc back • nothing ticked means the default"
	case m.picking:
		help = "↑/↓ move • enter choose • esc back"
	case m.editing:
		help = "enter save • esc cancel • ctrl+u clear • an empty value means the default"
	case m.screen == workScreen:
		help = "enter tasks • " + help
	case m.screen == checksScreen:
		help = "enter details • " + help
	case m.screen == settingsScreen && m.actions.Project != "":
		help = "enter open • p this project or all • " + help
	case m.screen == settingsScreen, m.screen == installScreen:
		help = "enter open • " + help
	}
	b.WriteString("\n\n" + dim.Render(help))
	return m.framed(b.String())
}

// inner is the width inside the frame.
func (m Model) inner() int { return min(m.width, 104) - 6 }

// framed draws a screen inside the frame, as wide as the window up to a readable width.
func (m Model) framed(body string) string {
	return frame.Width(m.inner() + 4).Render(body)
}

func (m Model) homeView() string {
	title := lipgloss.JoinVertical(lipgloss.Left,
		brand.Render("StackRudder"),
		chosen.Render("A layer over Claude Code and Codex"),
		"",
		dim.Render("Tracked work that survives the session,"),
		dim.Render("an independent check that proves its defects,"),
		dim.Render("and fewer tokens for the same result."))
	top := title
	if m.width >= 74 && m.height >= 26 {
		top = lipgloss.JoinHorizontal(lipgloss.Center, logo(), "    ", title)
	}
	var b strings.Builder
	b.WriteString(top + "\n\n" + heading.Render("Menu") + "\n")
	for i, item := range menu {
		label := fmt.Sprintf("%d  %s", i+1, item[0])
		if i+1 == quitRow {
			label = "   " + item[0]
		}
		b.WriteString(m.row(i, label) + "\n")
		if i == m.cursor[homeScreen] && item[1] != "" {
			b.WriteString(dim.Render("       "+item[1]) + "\n")
		}
	}
	if m.message != "" {
		b.WriteString("\n" + yellow.Render(cut(m.message, m.width*3)) + "\n")
	}
	b.WriteString("\n" + dim.Render("↑/↓ move • enter open • 1-4 go to • q quit"))
	return m.framed(b.String())
}

func (m Model) row(i int, text string) string {
	if i == *m.at() {
		return selected.Width(m.inner()).Render("▸ " + cut(text, m.inner()-2))
	}
	return "  " + cut(text, m.inner()-2)
}

func (m Model) workView() []string {
	if len(m.projects) == 0 {
		return []string{dim.Render("No tracked work. Agents track it for changes that take several steps.")}
	}
	if m.open {
		p := m.projects[m.cursor[workScreen]]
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
	if m.open {
		return m.checkDetail(m.checks[m.cursor[checksScreen]])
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
	week := 0.0
	for _, r := range m.checks {
		if time.Since(r.At) < 7*24*time.Hour {
			week += r.CostUSD
		}
	}
	spent += dim.Render(fmt.Sprintf("  last 7 days $%.2f", week))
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
		lines = append(lines, m.row(i, outcome[r.Outcome].Render(fmt.Sprintf("%-10s", r.Outcome))+fmt.Sprintf("%-8s %4.0fs  %s", spent, r.Seconds, reason)))
	}
	return lines
}

// checkDetail is all a check found, wrapped to the frame.
func (m Model) checkDetail(r finish.Record) []string {
	wrap := lipgloss.NewStyle().Width(max(m.inner(), 20))
	when := "date not recorded"
	if !r.At.IsZero() {
		when = r.At.Local().Format("2006-01-02 15:04")
	}
	lines := []string{outcome[r.Outcome].Render(r.Outcome) + dim.Render(fmt.Sprintf("  %s · %s · %.0f s · $%.3f", when, base(r.Root), r.Seconds, r.CostUSD))}
	if r.Model != "" {
		lines = append(lines, dim.Render("Reviewer: "+r.Model))
	}
	lines = append(lines, "")
	lines = append(lines, strings.Split(wrap.Render(r.Reason), "\n")...)
	if r.File != "" {
		lines = append(lines, "", heading.Render("Proof"), "  "+r.File, "  "+dim.Render("$ ")+r.Command)
	}
	if len(r.Notes) > 0 {
		lines = append(lines, "", heading.Render("Notes"))
		for _, n := range r.Notes {
			lines = append(lines, strings.Split(wrap.PaddingLeft(2).Render("• "+n), "\n")...)
		}
	}
	return lines
}

// settingsView lists the sections, or the settings of the open one.
func (m Model) settingsView() []string {
	scope := "For all projects"
	if m.project {
		scope = "Only for " + base(m.actions.Project) + ", over the values for all projects"
	}
	lines := []string{dim.Render(scope + "; a variable set in the shell wins over these"), ""}
	if !m.inGroup {
		for i, g := range settings.Groups {
			var names []string
			for _, s := range settings.Known {
				if s.Group == g {
					names = append(names, strings.ToLower(s.Label))
				}
			}
			lines = append(lines, m.row(i, g))
			if i == m.cursor[settingsScreen] {
				lines = append(lines, dim.Render("    "+strings.Join(names, ", ")))
			}
		}
		return lines
	}
	for i, s := range m.group() {
		value := m.shown()[s.Name]
		switch {
		case m.editing && i == m.inRow:
			value = m.input + "▏"
		case value == "" && m.project && m.values[s.Name] != "":
			value = dim.Render("as for all projects: " + m.values[s.Name])
		case value == "" && s.Default != "":
			value = dim.Render(s.Default)
		case value == "":
			value = dim.Render("default")
		case s.Means[value] != "":
			value += dim.Render(": " + s.Means[value])
		}
		if m.project && m.own[s.Name] != "" && m.values[s.Name] != "" {
			value += dim.Render("  (all projects: " + m.values[s.Name] + ")")
		}
		lines = append(lines, m.row(i, fmt.Sprintf("%-36s %s", s.Label, value)))
		if i == m.inRow {
			detail := s.Help
			if s.Default != "" {
				detail += " · default: " + s.Default
			}
			lines = append(lines, strings.Split(dim.Width(max(m.inner(), 20)).PaddingLeft(4).Render(detail+" · "+s.Name), "\n")...)
		}
	}
	return lines
}

// installView shows what is installed, the actions and each component.
func (m Model) installView() []string {
	var lines []string
	switch {
	case m.confirm:
		return []string{red.Render("Remove the links and the MCP servers that install added?"),
			dim.Render("Servers you added yourself stay. Your settings and records are kept.")}
	case m.busy != "":
		lines = append(lines, yellow.Render(m.busy+"…"))
	case m.status == nil:
		lines = append(lines, dim.Render("Checking the links and servers…"))
	default:
		lines = append(lines, m.status...)
	}
	lines = append(lines, "", heading.Render("Actions"))
	for i, a := range installRows {
		lines = append(lines, m.row(i, a[0]))
		if i == m.cursor[installScreen] {
			lines = append(lines, dim.Render("    "+a[1]))
		}
	}
	if len(m.components) > 0 {
		lines = append(lines, "", heading.Render("Components")+dim.Render("  enter adds or removes one; removing leaves what you added yourself"))
	}
	for j, c := range m.components {
		i := len(installRows) + j
		mark := red.Render("✗")
		if c.Unknown {
			mark = dim.Render("?")
		} else if c.On {
			mark = green.Render("✓")
		}
		lines = append(lines, m.row(i, mark+" "+c.Name))
		if i == m.cursor[installScreen] {
			lines = append(lines, dim.Render("    "+c.Help))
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
