package tui

import (
	"strings"
	"testing"
)

type switchSource struct {
	*storeSource
	id, selected string
}

func (s *switchSource) AgentChoices(id string) ([]AgentChoice, error) {
	return []AgentChoice{{ID: "one", Name: "One", Current: true, Available: true}, {ID: "two", Name: "Two", Available: true}}, nil
}
func (s *switchSource) SelectAgent(id, name, expected string) error {
	s.id, s.selected = id, name
	return nil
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
	press(m, "down", "enter")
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
		if !strings.Contains(m.View(), "Choose agent") {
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
	press(m, "down", "enter")
	if choice == nil || m.choice != choice || s.id != "p1" || s.applies != 0 {
		t.Fatal("lost pending edit")
	}
}
