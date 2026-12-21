package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/fsutil"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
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
	return filepath.Join(a.Home, "agents", id+".txt"), nil
}

func (a *App) preferred(id string) (agent.Adapter, error) {
	path, err := a.preferencePath(id)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return a.Adapter, nil
	}
	if err != nil {
		return nil, err
	}
	ad := a.adapter(strings.TrimSpace(string(b)))
	if ad == nil {
		return nil, fmt.Errorf("unknown saved agent %q", strings.TrimSpace(string(b)))
	}
	return ad, nil
}

func (s *tuiSource) AgentChoices(id string) ([]tui.AgentChoice, error) {
	current, err := s.a.preferred(id)
	if err != nil {
		return nil, err
	}
	var choices []tui.AgentChoice
	for _, ad := range s.a.adapters() {
		choices = append(choices, tui.AgentChoice{ID: ad.Name(), Name: ad.DisplayName(), Current: ad.Name() == current.Name(), Available: ad.Available() == nil})
	}
	return choices, nil
}

func (s *tuiSource) SelectAgent(id, name, expected string) error {
	ad := s.a.adapter(name)
	if ad == nil {
		return fmt.Errorf("unknown agent %q", name)
	}
	if err := ad.Available(); err != nil {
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
	current, err := s.a.preferred(id)
	if err != nil {
		return err
	}
	if current.Name() != expected {
		return errors.New("agent changed in another window; press F2 to choose again")
	}
	if err := fsutil.WriteFileAtomic(path, []byte(name+"\n"), 0600); err != nil {
		return err
	}
	for _, pc := range s.pcs {
		if pc.Store.Project.ID == id {
			pc.Selected = ad
		}
	}
	return nil
}

// Legacy records without an agent predate the switcher.
func (a *App) original(name string) agent.Adapter {
	if name == "" {
		return a.Adapter
	}
	return a.adapter(name)
}
