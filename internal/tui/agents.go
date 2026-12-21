package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// AgentSource addresses projects by registry ID, even when the project was
// opened directly from its working directory.
type AgentSource interface {
	AgentChoices(id string) ([]AgentChoice, error)
	SelectAgent(id, name, expected string) error
}
type AgentChoice struct {
	ID, Name           string
	Current, Available bool
}
type agentSwitcher struct {
	id, project string
	expected    string
	choices     []AgentChoice
	cur         int
}

func (m *Model) openAgents() {
	src, ok := m.src.(AgentSource)
	if !ok {
		return
	}
	id, name := m.view.ID, m.view.Name
	if m.screen == scrPicker {
		rows := m.visibleRows()
		if m.pickCur >= len(rows) {
			return
		}
		r := rows[m.pickCur]
		if r.Missing || r.Err != "" {
			m.setStatus("Choose an available project")
			return
		}
		id, name = r.Key, r.Name
	}
	choices, err := src.AgentChoices(id)
	if err != nil {
		m.setError(err)
		return
	}
	if len(choices) == 0 {
		return
	}
	sw := &agentSwitcher{id: id, project: name, choices: choices}
	for i, c := range choices {
		if c.Current {
			sw.cur = i
			sw.expected = c.ID
		}
	}
	m.switcher = sw
}

func (m *Model) switchAgent(key string) {
	sw := m.switcher
	switch key {
	case "esc", "q", "h", "H":
		m.switcher = nil
	case "up", "k":
		sw.cur = max(0, sw.cur-1)
	case "down", "j":
		sw.cur = min(len(sw.choices)-1, sw.cur+1)
	case "enter":
		c := sw.choices[sw.cur]
		m.switcher = nil
		if err := m.src.(AgentSource).SelectAgent(sw.id, c.ID, sw.expected); err != nil {
			m.setError(err)
			return
		}
		m.setStatus(sw.project + " will use " + c.Name + " for new sessions")
		if m.screen != scrPicker {
			m.reload()
		}
	}
}

func (m *Model) viewAgents() []string {
	sw := m.switcher
	lines := []string{stBold.Render("Choose agent"), stMuted.Render(cut(sw.project, max(m.width-12, 10))), ""}
	for i, c := range sw.choices {
		label := c.Name
		if c.Current {
			label += "  (current)"
		}
		if !c.Available {
			label += "  (unavailable)"
		}
		if i == sw.cur {
			label = stAccent.Render(gCursor.in(m.icons) + " " + label)
		} else {
			label = "  " + label
		}
		lines = append(lines, label)
	}
	lines = append(lines, "", stMuted.Render("For new builds and planning."), stMuted.Render("Reopen uses the original agent."))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cMoss).Padding(0, 2).Render(strings.Join(lines, "\n"))
	body := strings.Split(box, "\n")
	return append(pad(body, max(0, m.height-2)), m.footer("", false, []hint{{"up/down", "choose"}, {"enter", "save"}, {"esc", "cancel"}})...)
}
