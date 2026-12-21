package cli

import (
	"errors"
	"testing"
	"time"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent/agenttest"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent/codex"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

type secondAgent struct{ agenttest.Fake }

func (*secondAgent) Name() string        { return "second" }
func (*secondAgent) DisplayName() string { return "Second" }

func TestProjectAgentSwitchAndReopen(t *testing.T) {
	a, first, _ := newApp(t, nil)
	second := &secondAgent{}
	a.Others = []agent.Adapter{second}
	src := newTUISource(a)
	v, err := src.Load("")
	if err != nil {
		t.Fatal(err)
	}
	stale := v.Prefs.Clone()
	p := v.Prefs.Clone()
	p.Harness = "second"
	if err := src.SavePreferences(v.ID, "", p); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*tuiSource{src, newTUISource(a)} {
		view, err := s.Load("")
		if err != nil || view.Agent != "Second" {
			t.Fatal(view.Agent, err)
		}
	}
	if other, err := a.preferences("another"); err != nil || other.Harness != first.Name() {
		t.Fatal(other, err)
	}
	if _, stderr, code := run(a, "", "resume", "--fresh"); code != 0 || len(second.Specs) != 1 {
		t.Fatal(stderr)
	}
	if err := src.SavePreferences(v.ID, "", stale); err == nil {
		t.Fatal("overwrote concurrent switch")
	}
	p, err = a.preferences(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Harness = first.Name()
	if err := src.SavePreferences(v.ID, "", p); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(a, "", "resume"); code != 0 || len(second.Specs) != 2 || second.Specs[1].ResumeNativeID != second.Specs[0].NativeID {
		t.Fatal(stderr, second.Specs)
	}
	if _, stderr, code := run(a, "", "concierge"); code != 0 || len(first.Specs) != 1 {
		t.Fatal(stderr)
	}
	second.Unavailable = errors.New("offline")
	p, err = a.preferences(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Harness = "second"
	if err := src.SavePreferences(v.ID, "", p); err == nil {
		t.Fatal("saved unavailable agent")
	}
	if ad, err := a.preferences(v.ID); err != nil || ad.Harness != first.Name() {
		t.Fatal(err)
	}
}

func TestCodexThreadBinding(t *testing.T) {
	env := map[string]string{"HOPBACK_SESSION": "launch"}
	a, _, root := newApp(t, env)
	a.Others = []agent.Adapter{codex.New()}
	m := managerFor(t, root)
	if err := m.Create(model.Session{ID: "launch", Launched: true, Agent: "codex", Role: "build", Status: "active", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, thread := range []string{"", "original", "nested"} {
		env["CODEX_THREAD_ID"] = thread
		if _, stderr, code := run(a, "", "context"); code != 0 {
			t.Fatal(stderr)
		}
		s, err := m.Get("launch")
		want := "original"
		if thread == "" {
			want = ""
		}
		if err != nil || s.NativeSessionID != want {
			t.Fatal(s, err)
		}
	}
	delete(env, "HOPBACK_SESSION")
	env["CODEX_THREAD_ID"] = "original"
	pc, err := a.open("")
	if err != nil {
		t.Fatal(err)
	}
	attr, _, err := pc.Sessions.Current()
	if err != nil || attr.Agent != "codex" || attr.Session != "launch" {
		t.Fatal(attr, err)
	}
}
