package agent

import (
	"cmp"
	"maps"
	"slices"
)

type Settings struct {
	Harness string `json:"harness,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
}

// Preferences are local to one project. Empty task fields inherit independently.
type Preferences struct {
	SchemaVersion int                 `json:"schema_version"`
	Revision      int                 `json:"revision"`
	Harness       string              `json:"harness"`
	Defaults      map[string]Settings `json:"defaults"`
	Tasks         map[string]Settings `json:"tasks"`
}

func (p Preferences) Clone() Preferences {
	p.Defaults = maps.Clone(p.Defaults)
	p.Tasks = maps.Clone(p.Tasks)
	return p
}

func (p Preferences) Resolve(task string) Settings {
	t := p.Tasks[task]
	h := cmp.Or(t.Harness, p.Harness)
	d := p.Defaults[h]
	return Settings{Harness: h, Model: cmp.Or(t.Model, d.Model), Effort: cmp.Or(t.Effort, d.Effort)}
}

// Checked is shared by launch and display. A missing model cannot safely
// supply effort options. Never pass an unverified value to the CLI.
func (s Settings) Checked(c Catalog) (Settings, string) {
	if s.Model == "" && s.Effort == "" {
		return s, ""
	}
	if len(c) == 0 {
		return Settings{Harness: s.Harness}, "Discovery unavailable. Using CLI defaults."
	}
	m, ok := c.Find(s.Model)
	if !ok {
		return Settings{Harness: s.Harness}, "Model unavailable. Using CLI defaults."
	}
	if s.Effort != "" && !slices.Contains(m.Efforts, s.Effort) {
		s.Effort = ""
		return s, "Unsupported effort. Using CLI default effort."
	}
	return s, ""
}

// Clear only explicit efforts known to be incompatible. A project change
// can also invalidate effort-only overrides on inheriting tasks.
func (p Preferences) ClearIncompatible(task string, c Catalog) int {
	h := p.Resolve(task).Harness
	count := 0
	clearEffort := func(id string, s Settings) Settings {
		effective := p.Resolve(id)
		if effective.Harness == h && s.Effort != "" {
			if m, ok := c.Find(effective.Model); ok && !slices.Contains(m.Efforts, s.Effort) {
				s.Effort = ""
				count++
			}
		}
		return s
	}
	if task == "" {
		p.Defaults[h] = clearEffort("", p.Defaults[h])
	}
	for id, s := range p.Tasks {
		if task != "" && task != id {
			continue
		}
		s = clearEffort(id, s)
		if s == (Settings{}) {
			delete(p.Tasks, id)
		} else {
			p.Tasks[id] = s
		}
	}
	return count
}
