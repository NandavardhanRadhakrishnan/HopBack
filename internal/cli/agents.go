package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/fsutil"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/registry"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/session"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/tui"
)

func (a *App) adapters() []agent.Adapter { return append([]agent.Adapter{a.Adapter}, a.Others...) }

func (a *App) adapter(name string) agent.Adapter {
	for _, ad := range a.adapters() {
		if ad.Name() == name {
			return ad
		}
	}
	return nil
}

// A launched agent may learn its native ID only after startup. Bind it once,
// under the session lock, without replacing a previously captured thread.
func (a *App) bindNativeID(m *session.Manager) error {
	id := a.Env("HOPBACK_SESSION")
	if id == "" {
		return nil
	}
	s, err := m.Get(id)
	if err != nil || !s.Launched || s.Status != "active" || s.NativeSessionID != "" {
		return nil
	}
	ad := a.adapter(s.Agent)
	if ad == nil {
		return nil
	}
	native, ok := ad.DetectSession(a.Env)
	if !ok {
		return nil
	}
	_, err = m.Update(id, func(cur *model.Session) []model.Event {
		if cur.Launched && cur.Status == "active" && cur.Agent == s.Agent && cur.NativeSessionID == "" {
			cur.NativeSessionID = native
		}
		return nil
	})
	return err
}

func (a *App) preferencePath(id string) (string, error) {
	if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
		return "", fmt.Errorf("invalid project ID %q", id)
	}
	return filepath.Join(a.Home, "agents", id+".json"), nil
}

func (a *App) preferences(id string) (agent.Preferences, error) {
	p := agent.Preferences{SchemaVersion: 1, Harness: a.Adapter.Name(), Defaults: map[string]agent.Settings{}, Tasks: map[string]agent.Settings{}}
	path, err := a.preferencePath(id)
	if err != nil {
		return p, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		legacy, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".txt")
		if errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
		if err != nil {
			return p, err
		}
		p.Harness = strings.TrimSpace(string(legacy))
	} else if err != nil {
		return p, err
	} else {
		p = agent.Preferences{}
		if err := json.Unmarshal(b, &p); err != nil {
			return p, err
		}
	}
	return p, a.validatePreferences(p)
}

func (a *App) validatePreferences(p agent.Preferences) error {
	if p.SchemaVersion != 1 || p.Defaults == nil || p.Tasks == nil || a.adapter(p.Harness) == nil {
		return errors.New("invalid launch preferences or unknown harness")
	}
	for h, d := range p.Defaults {
		if a.adapter(h) == nil || d.Harness != "" {
			return fmt.Errorf("invalid defaults for %q", h)
		}
	}
	for id, t := range p.Tasks {
		if id == "" || (t.Harness != "" && a.adapter(t.Harness) == nil) || (t.Model != "" && t.Harness == "") {
			return fmt.Errorf("invalid launch preferences for %q", id)
		}
	}
	return nil
}

func (s *tuiSource) AgentChoices(id string) (agent.Preferences, []tui.AgentChoice, error) {
	p, err := s.a.preferences(id)
	var choices []tui.AgentChoice
	for _, ad := range s.a.adapters() {
		choices = append(choices, tui.AgentChoice{ID: ad.Name(), Name: ad.DisplayName(), Available: ad.Available() == nil})
	}
	return p, choices, err
}

// Capture the project directory before returning a background command.
// Bubble Tea may change the active project while discovery is running.
func (s *tuiSource) Discovery(id, name string) func() agent.Catalog {
	ad := s.a.adapter(name)
	for _, pc := range s.pcs {
		if pc.Store.Project.ID == id {
			dir := pc.Root
			return func() agent.Catalog { return agent.Discover(ad, dir) }
		}
	}
	home := s.a.Home
	return func() agent.Catalog {
		e, err := registry.Lookup(home, id)
		if err != nil {
			return nil
		}
		return agent.Discover(ad, e.Path)
	}
}

func (s *tuiSource) SavePreferences(id, task string, p agent.Preferences) error {
	if err := s.a.validatePreferences(p); err != nil {
		return err
	}
	if err := s.a.adapter(p.Resolve(task).Harness).Available(); err != nil {
		return err
	}
	path, err := s.a.preferencePath(id)
	if err != nil {
		return err
	}
	lock, err := fsutil.AcquireLock(path+".lock", time.Second)
	if err != nil {
		return err
	}
	defer lock.Release()
	current, err := s.a.preferences(id)
	if err != nil {
		return err
	}
	if current.Revision != p.Revision {
		return errors.New("preferences changed in another window. Press h to reload")
	}
	p.Revision++
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, append(data, '\n'), 0600)
}

// Legacy records without an agent predate the switcher.
func (a *App) original(name string) agent.Adapter {
	if name == "" {
		return a.Adapter
	}
	return a.adapter(name)
}
