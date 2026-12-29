package tui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/TheHypnoo/stackrudder/internal/settings"
)

// guideSteps are the first run's screens: the components, then the settings that matter most.
var guideSteps = []string{"", "STACKRUDDER_CHECK", "STACKRUDDER_REVIEWER"}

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

// listing tells whether the setting under the cursor lists servers.
func (m Model) listing() bool {
	s, ok := m.setting()
	return ok && s.List
}
