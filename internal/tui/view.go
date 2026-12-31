package tui

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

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
		if r.Partial {
			reason = "[partial] " + reason
		}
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
	lines := []string{outcome[r.Outcome].Render(r.Outcome) + dim.Render(fmt.Sprintf("  %s · %s · %.0f s · $%.3f", when, base(cmp.Or(r.Root, r.Session)), r.Seconds, r.CostUSD))}
	if r.Partial {
		lines = append(lines, dim.Render("Partial review · work still open at review time"))
	}
	if r.Model != "" {
		lines = append(lines, dim.Render("Reviewer: "+r.Model))
	}
	lines = append(lines, "")
	lines = append(lines, strings.Split(wrap.Render(r.Reason), "\n")...)
	if r.File != "" {
		lines = append(lines, "", heading.Render("Proof"), "  "+r.File, "  "+dim.Render("$ ")+r.Command)
	}
	if len(r.Decisions) > 0 {
		lines = append(lines, "", heading.Render("Design decisions"))
		for _, d := range r.Decisions {
			lines = append(lines, strings.Split(wrap.PaddingLeft(2).Render("• "+d), "\n")...)
		}
	}
	if len(r.Notes) > 0 {
		lines = append(lines, "", heading.Render("Notes"))
		for _, n := range r.Notes {
			lines = append(lines, strings.Split(wrap.PaddingLeft(2).Render("• "+n), "\n")...)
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
