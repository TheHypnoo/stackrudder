package tui

import (
	"bytes"

	tea "github.com/charmbracelet/bubbletea"
)

// Component is one part that install adds, such as a link or an MCP server.
type Component struct {
	Name, Help  string
	On, Unknown bool
}

// installRows are the install screen's actions, above its components.
var installRows = [][2]string{
	{"Install the links", "start installed clients through StackRudder"},
	{"Install the links and the MCP servers", "also engram, codegraph and context7, where missing"},
	{"Uninstall", "remove the links and the servers that install added"},
}

type statusMsg []string

type componentsMsg []Component

type doneMsg struct {
	output string
	err    error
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
