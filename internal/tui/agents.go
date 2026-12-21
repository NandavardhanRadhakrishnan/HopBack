package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	tea "github.com/charmbracelet/bubbletea"
)

type AgentSource interface {
	AgentChoices(id string) (agent.Preferences, []AgentChoice, error)
	Discovery(id, name string) func() agent.Catalog
	SavePreferences(id, task string, p agent.Preferences) error
}
type AgentChoice struct {
	ID, Name  string
	Available bool
}
type agentSwitcher struct {
	id, scope, task string
	draft           agent.Preferences
	choices         []AgentChoice
	field           int
	reset           bool
	pending         bool
}

type catalogMsg struct {
	id, harness string
	generation  int
	models      agent.Catalog
}

func (m *Model) discover(id string, harnesses ...string) tea.Cmd {
	src, ok := m.src.(AgentSource)
	if !ok {
		return nil
	}
	m.generation++
	generation := m.generation
	m.catalogs = map[string]agent.Catalog{}
	var cmds []tea.Cmd
	for _, h := range harnesses {
		probe := src.Discovery(id, h)
		cmds = append(cmds, func() tea.Msg { return catalogMsg{id, h, generation, probe()} })
	}
	return tea.Batch(cmds...)
}

func (m *Model) discoverBacklog() tea.Cmd {
	var names []string
	for _, task := range m.view.Snapshot.Backlog.Items {
		s := m.view.Prefs.Resolve(task.ID)
		if (s.Model != "" || s.Effort != "") && !slices.Contains(names, s.Harness) {
			names = append(names, s.Harness)
		}
	}
	return m.discover(m.view.ID, names...)
}

func (m *Model) openAgents() tea.Cmd {
	src, ok := m.src.(AgentSource)
	if !ok {
		return nil
	}
	id, scope, task := m.view.ID, m.view.Name, ""
	if m.screen == scrPicker {
		rows := m.visibleRows()
		if m.pickCur >= len(rows) {
			return nil
		}
		r := rows[m.pickCur]
		if r.Missing || r.Err != "" {
			m.setStatus("Choose an available project")
			return nil
		}
		id, scope = r.Key, r.Name
	} else if m.tab == tabBacklog && len(m.tasks()) > 0 {
		task = m.tasks()[m.cur[tabBacklog]].ID
		scope = task
	}
	p, choices, err := src.AgentChoices(id)
	if err != nil {
		m.setError(err)
		return nil
	}
	if len(choices) == 0 {
		return nil
	}
	m.switcher = &agentSwitcher{id: id, scope: scope, task: task, draft: p.Clone(), choices: choices}
	var names []string
	for _, c := range choices {
		if c.Available {
			names = append(names, c.ID)
		}
	}
	cmd := m.discover(id, names...)
	for _, ch := range choices {
		if !ch.Available {
			m.catalogs[ch.ID] = nil
		}
	}
	return cmd
}

func cycle(options []string, current string, delta int) string {
	i := slices.Index(options, current)
	if i < 0 {
		return options[0]
	}
	return options[(i+delta+len(options))%len(options)]
}

func (sw *agentSwitcher) fields() agent.Settings {
	if sw.task != "" {
		return sw.draft.Tasks[sw.task]
	}
	s := sw.draft.Defaults[sw.draft.Harness]
	s.Harness = sw.draft.Harness
	return s
}

func (sw *agentSwitcher) change(delta int, c agent.Catalog) {
	p := &sw.draft
	s := sw.fields()
	effective := p.Resolve(sw.task)
	options := []string{""}
	if sw.field != 0 && len(c) == 0 {
		return
	}
	switch sw.field {
	case 0:
		if sw.task == "" {
			options = nil
		}
		for _, ch := range sw.choices {
			options = append(options, ch.ID)
		}
		s.Harness = cycle(options, s.Harness, delta)
		if sw.task == "" {
			p.Harness = s.Harness
			return
		}
		if s.Model != "" {
			s.Model = ""
			sw.reset = true
		}
	case 1:
		for _, model := range c {
			options = append(options, model.ID)
		}
		s.Model = cycle(options, s.Model, delta)
		if s.Model != "" {
			s.Harness = effective.Harness
			sw.reset = false
		}
	case 2:
		model, ok := c.Find(effective.Model)
		if !ok {
			return
		}
		s.Effort = cycle(append(options, model.Efforts...), s.Effort, delta)
	}
	if sw.task == "" {
		s.Harness = ""
		p.Defaults[p.Harness] = s
	} else {
		p.Tasks[sw.task] = s
	}
}

func (m *Model) switchAgent(key string) {
	sw := m.switcher
	effective := sw.draft.Resolve(sw.task)
	c, ready := m.catalogs[effective.Harness]
	sw.pending = false
	switch key {
	case "esc", "q", "h", "H":
		m.switcher = nil
	case "up", "k":
		sw.field = max(0, sw.field-1)
	case "down", "j":
		sw.field = min(2, sw.field+1)
	case "left":
		sw.change(-1, c)
	case "right":
		sw.change(1, c)
	case "enter":
		// If the user saves while discovery is pending, validate affected
		// efforts first. A failed probe preserves settings for the next retry.
		if !ready && sw.hasEffort(effective.Harness) {
			sw.pending = true
			return
		}
		m.switcher = nil
		n := sw.draft.ClearIncompatible(sw.task, c)
		if err := m.src.(AgentSource).SavePreferences(sw.id, sw.task, sw.draft); err != nil {
			m.setError(err)
			return
		}
		note := "Saved launch preferences for " + sw.scope
		if n > 0 {
			note += fmt.Sprintf(" · cleared incompatible effort (%d)", n)
		}
		m.setStatus(note)
		if m.screen != scrPicker {
			m.reload()
		}
	}
}

func (sw *agentSwitcher) hasEffort(h string) bool {
	if sw.task != "" {
		return sw.draft.Tasks[sw.task].Effort != ""
	}
	if sw.draft.Defaults[h].Effort != "" {
		return true
	}
	for _, t := range sw.draft.Tasks {
		if t.Effort != "" && (t.Harness == "" || t.Harness == h) {
			return true
		}
	}
	return false
}

func (m *Model) viewAgents() []string {
	sw := m.switcher
	s := sw.fields()
	e := sw.draft.Resolve(sw.task)
	c, ready := m.catalogs[e.Harness]
	title := "Project " + sw.scope
	if sw.task != "" {
		title = "Task " + sw.task
	}
	name := e.Harness
	available := false
	for _, ch := range sw.choices {
		if ch.ID == e.Harness {
			name = ch.Name
			available = ch.Available
		}
	}
	value := func(raw, resolved string) string {
		if sw.task != "" && raw == "" {
			return "Inherit (" + cmp.Or(resolved, "CLI default") + ")"
		}
		return cmp.Or(raw, "CLI default")
	}
	values := []string{name, value(s.Model, e.Model), value(s.Effort, e.Effort)}
	if s.Harness == "" {
		values[0] = "Inherit (" + name + ")"
	}
	note := "Reopen keeps the original harness."
	switch {
	case !available:
		note = "Harness unavailable"
	case sw.pending:
		note = "Checking effort before saving… Esc cancels."
	case !ready:
		note = "Discovering models…"
	case len(c) == 0:
		note = "Discovery failed. Using CLI defaults."
	default:
		p := sw.draft.Clone()
		if n := p.ClearIncompatible(sw.task, c); n > 0 {
			note = fmt.Sprintf("Save clears incompatible effort (%d).", n)
		} else if _, warning := e.Checked(c); warning != "" {
			note = warning
		}
	}
	if len(c) == 0 {
		values[1] = "CLI default (disabled)"
		values[2] = values[1]
	}
	if sw.reset {
		note = "Model reset to Inherit. " + note
	}
	lines := []string{" " + stBold.Render(title+" · Launch preferences")}
	for i, label := range []string{"Harness", "Model", "Effort"} {
		line := fmt.Sprintf("%-9s %s", label, values[i])
		if i == sw.field {
			line = stAccent.Render(gCursor.in(m.icons) + " " + line)
		} else {
			line = "  " + line
		}
		lines = append(lines, line)
	}
	return append(lines, " "+stMuted.Render(note), " "+stAccent.Render("↑↓ field   ←→ change   enter save   esc cancel"))
}

func (m *Model) launchLabel(task string) string {
	s := m.view.Prefs.Resolve(task)
	if s.Harness == "" {
		return ""
	}
	if c, ready := m.catalogs[s.Harness]; ready {
		s, _ = s.Checked(c)
	}
	effort := cmp.Or(s.Effort, "default")
	model := cmp.Or(s.Model, "default")
	width := max(20, m.width-22)
	if len(s.Harness)+len(model)+len(effort)+6 > width {
		return strings.Join([]string{s.Harness, cut(model, max(1, width-len(s.Harness)-len(effort)-2)), effort}, "/")
	}
	return strings.Join([]string{s.Harness, model, effort}, " / ")
}
