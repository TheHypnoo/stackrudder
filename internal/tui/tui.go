// Package tui is StackRudder's terminal interface: tracked work, checks, settings and setup.
package tui

import (
	"io"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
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

// changedMsg holds the checks once their checkouts were read.
type changedMsg []finish.Record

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
