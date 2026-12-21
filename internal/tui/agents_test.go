package tui

import (
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
)

type switchSource struct {
	*storeSource
	id, selected string
	saved        agent.Preferences
	models       agent.Catalog
}

func (s *switchSource) AgentChoices(id string) (agent.Preferences, []AgentChoice, error) {
	p := s.saved
	if p.Harness == "" {
		p = agent.Preferences{Harness: "one", Defaults: map[string]agent.Settings{}, Tasks: map[string]agent.Settings{}}
	}
	return p, []AgentChoice{{ID: "one", Name: "One", Available: true}, {ID: "two", Name: "Two", Available: true}}, nil
}
func (s *switchSource) Discovery(id, name string) func() agent.Catalog {
	return func() agent.Catalog { return s.models }
}
func (s *switchSource) SavePreferences(id, task string, p agent.Preferences) error {
	s.id, s.selected, s.saved = id, p.Resolve(task).Harness, p
	return nil
}
func (s *switchSource) Load(key string) (ProjectView, error) {
	v, err := s.storeSource.Load(key)
	v.Prefs, _, _ = s.AgentChoices(v.ID)
	return v, err
}

func TestGlobalSwitcher(t *testing.T) {
	s := &switchSource{storeSource: newSource(t, "work")}
	m, err := New(s, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "/", "h", "H")
	if m.filter != "hH" || m.switcher != nil {
		t.Fatal("agent shortcut intercepted filter input")
	}
	press(m, "esc", "/", "g", "a", "enter", "h")
	if !strings.Contains(m.View(), "gamma") {
		t.Fatal(m.View())
	}
	press(m, "right", "enter")
	if s.id != "p3" || s.selected != "two" || m.filter != "ga" {
		t.Fatal(s.id, s.selected)
	}
	m, err = New(s, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range []tab{tabBrief, tabBacklog, tabDecisions, tabFeedback} {
		m.tab = tab
		press(m, "h")
		if !strings.Contains(m.View(), "Launch preferences") {
			t.Fatal(m.View())
		}
		press(m, "esc")
		if m.tab != tab || m.switcher != nil || s.id != "p3" {
			t.Fatal(tab)
		}
	}
	m.tab = tabBacklog
	press(m, "H")
	if m.switcher == nil {
		t.Fatal("uppercase H did not open switcher")
	}
	press(m, "h", "s")
	choice := m.choice
	press(m, "h")
	press(m, "right", "enter")
	if choice == nil || m.choice != choice || s.id != "p1" || s.applies != 0 {
		t.Fatal("lost pending edit")
	}
}

func TestTaskPreferences(t *testing.T) {
	s := &switchSource{storeSource: newSource(t, "work", "later")}
	m, err := New(s, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "2")
	open := func() {
		press(m, "h")
		m.Update(catalogMsg{"p1", "one", m.generation, agent.Catalog{{ID: "a", Default: true, Efforts: []string{"high"}}}})
		m.Update(catalogMsg{"p1", "two", m.generation, agent.Catalog{{ID: "b", Default: true, Efforts: []string{"low"}}}})
	}
	open()
	if v := m.View(); !strings.Contains(v, "Task T-1") || !strings.Contains(v, "work") || strings.Count(v, "Inherit") != 3 || strings.Count(v, "\n") != 23 {
		t.Fatal(v)
	}
	press(m, "down", "right", "down", "right", "enter")
	if got := s.saved.Tasks["T-1"]; got != (agent.Settings{Harness: "one", Model: "a", Effort: "high"}) {
		t.Fatal(got)
	}
	if v := m.View(); !strings.Contains(v, "one / a / high") || !strings.Contains(v, "one / default / default") {
		t.Fatal(v)
	}
	open()
	press(m, "right")
	if v := m.View(); !strings.Contains(v, "Model reset to Inherit") || !strings.Contains(v, "clears incompatible") {
		t.Fatal(v)
	}
	press(m, "esc")
	if s.saved.Tasks["T-1"].Model != "a" {
		t.Fatal("cancel mutated task")
	}
	open()
	press(m, "down", "left", "enter")
	if got := s.saved.Tasks["T-1"]; got.Model != "" || got.Harness != "one" {
		t.Fatal(got)
	}
	open()
	press(m, "right", "enter")
	if got := s.saved.Tasks["T-1"]; got.Harness != "two" || got.Effort != "" {
		t.Fatal(got)
	}
	open()
	press(m, "right", "enter")
	if _, ok := s.saved.Tasks["T-1"]; ok {
		t.Fatal("did not clear overrides")
	}
	open()
	press(m, "down", "down", "right", "enter")
	if got := s.saved.Tasks["T-1"]; got != (agent.Settings{Effort: "high"}) {
		t.Fatal(got)
	}
	press(m, "1")
	open()
	press(m, "right", "down", "right", "enter")
	if s.saved.Defaults["two"].Model != "b" || s.saved.Tasks["T-1"].Effort != "" {
		t.Fatal(s.saved)
	}
	open()
	press(m, "left", "down", "right", "enter")
	if s.saved.Defaults["two"].Model != "b" || s.saved.Defaults["one"].Model != "a" {
		t.Fatal(s.saved)
	}
	press(m, "h")
	m.Update(catalogMsg{"p1", "one", m.generation, nil})
	press(m, "down", "right", "down", "right")
	if v := m.View(); !strings.Contains(v, "Discovery failed") || strings.Count(v, "disabled") != 2 {
		t.Fatal(v)
	}
	press(m, "enter")
	if s.saved.Defaults["one"].Model != "a" {
		t.Fatal("discovery failure erased preference")
	}
}

func TestSaveWhileDiscovering(t *testing.T) {
	s := &switchSource{storeSource: newSource(t, "work"), saved: agent.Preferences{
		Harness: "one", Defaults: map[string]agent.Settings{},
		Tasks: map[string]agent.Settings{"T-1": {Effort: "high"}},
	}}
	m, err := New(s, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "2", "h", "left", "enter")
	if m.switcher == nil || !m.switcher.pending {
		t.Fatal("saved before validating")
	}
	catalog := agent.Catalog{{ID: "small", Default: true, Efforts: []string{"low"}}}
	m.Update(catalogMsg{"p1", "two", m.generation - 1, catalog})
	if m.switcher == nil {
		t.Fatal("accepted stale result")
	}
	m.Update(catalogMsg{"p1", "two", m.generation, catalog})
	if m.switcher != nil || s.saved.Tasks["T-1"] != (agent.Settings{Harness: "two"}) {
		t.Fatal(s.saved)
	}
}
