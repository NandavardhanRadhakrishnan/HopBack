package session

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

func TestCheckpoint_SavesAndKeepsSessionActive(t *testing.T) {
	m := newManager(t, nil)
	must(t, m.Create(model.Session{ID: "s1", Role: "build", Agent: "fake-agent", Status: "active", StartedAt: fixed}))
	cp, err := m.Checkpoint("s1", []byte(goodHandoff))
	must(t, err)
	if cp.File != "sessions/s1.checkpoint-1.md" || !cp.At.Equal(fixed) {
		t.Fatal(cp)
	}
	m.Store.Now = func() time.Time { return fixed.Add(time.Hour) }
	cp2, err := m.Checkpoint("s1", []byte(goodHandoff+"more\n"))
	must(t, err)
	if cp2.File != "sessions/s1.checkpoint-2.md" {
		t.Fatal(cp2)
	}
	s, _ := m.Get("s1")
	if s.Status != "active" || s.ParkedAt != nil || s.Handoff != "" || len(s.Checkpoints) != 2 || s.LastCheckpoint().File != cp2.File {
		t.Fatal(s)
	}
	if !s.LastActivity().Equal(fixed.Add(time.Hour)) {
		t.Fatal("checkpoint not counted as activity:", s.LastActivity())
	}
	for _, f := range []string{cp.File, cp2.File} {
		if _, err := os.Stat(m.Store.Path(f)); err != nil {
			t.Fatal("earlier checkpoint not kept:", f, err)
		}
	}
	if lastEventType(m) != model.EvSessionCheckpointed {
		t.Fatal(lastEventType(m))
	}
}

func TestCheckpoint_MissingSectionsWritesNothing(t *testing.T) {
	m := newManager(t, nil)
	must(t, m.Create(model.Session{ID: "s1", Role: "build", Status: "active", StartedAt: fixed}))
	_, err := m.Checkpoint("s1", []byte("## Objective\nx\n## Done\nx\n"))
	var ce *CheckpointError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "handoff section: Stopped at") || !strings.Contains(err.Error(), "handoff section: Next step") {
		t.Fatal(err)
	}
	s, _ := m.Get("s1")
	if len(s.Checkpoints) != 0 || lastEventType(m) != model.EvSessionStarted {
		t.Fatal(s, lastEventType(m))
	}
	if _, err := os.Stat(m.Store.Path("sessions/s1.checkpoint-1.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("checkpoint file written despite refusal")
	}
}

func TestCheckpoint_RefusesNonActiveAndConcierge(t *testing.T) {
	m := newManager(t, nil)
	must(t, m.Create(model.Session{ID: "p", Role: "build", Status: "parked", StartedAt: fixed}))
	must(t, m.Create(model.Session{ID: "c", Role: "concierge", Status: "active", StartedAt: fixed}))
	if _, err := m.Checkpoint("p", []byte(goodHandoff)); err == nil || !strings.Contains(err.Error(), "park` again") {
		t.Fatal(err)
	}
	if _, err := m.Checkpoint("c", []byte(goodHandoff)); err == nil || !strings.Contains(err.Error(), "only build sessions") {
		t.Fatal(err)
	}
	if _, err := m.Checkpoint("nope", []byte(goodHandoff)); err == nil {
		t.Fatal("unknown session accepted")
	}
}

func TestLatestCheckpoint(t *testing.T) {
	at := func(h int) *time.Time { v := fixed.Add(time.Duration(h) * time.Hour); return &v }
	cps := func(hs ...int) []model.Checkpoint {
		var out []model.Checkpoint
		for i, h := range hs {
			out = append(out, model.Checkpoint{At: *at(h), File: "f" + string(rune('1'+i))})
		}
		return out
	}
	parked := model.Session{ID: "p", Role: "build", Status: "parked", StartedAt: fixed, ParkedAt: at(5), Checkpoints: cps(1, 2)}
	for name, tc := range map[string]struct {
		sessions []model.Session
		exclude  string
		want     string // session ID, "" for none
	}{
		"none":                       {nil, "", ""},
		"only a park":                {[]model.Session{parked}, "", ""},
		"interrupted after the park": {[]model.Session{parked, {ID: "i", Role: "build", Status: "interrupted", StartedAt: *at(6), Checkpoints: cps(7)}}, "", "i"},
		"checkpoint older than park": {[]model.Session{{ID: "i", Role: "build", Status: "interrupted", StartedAt: fixed, Checkpoints: cps(3)}, parked}, "", ""},
		"current session excluded":   {[]model.Session{parked, {ID: "me", Role: "build", Status: "active", StartedAt: *at(6), Checkpoints: cps(7)}}, "me", ""},
		"newer session without one":  {[]model.Session{parked, {ID: "i", Role: "build", Status: "interrupted", StartedAt: *at(6), Checkpoints: cps(7)}, {ID: "j", Role: "build", Status: "interrupted", StartedAt: *at(8)}}, "", "i"},
		"concierge ignored":          {[]model.Session{parked, {ID: "c", Role: "concierge", Status: "completed", StartedAt: *at(6), Checkpoints: cps(7)}}, "", ""},
	} {
		s, cp := LatestCheckpoint(tc.sessions, tc.exclude)
		got := ""
		if s != nil {
			got = s.ID
			if cp == nil || !cp.At.Equal(s.LastCheckpoint().At) {
				t.Fatalf("%s: checkpoint %v", name, cp)
			}
		}
		if got != tc.want {
			t.Fatalf("%s: got %q want %q", name, got, tc.want)
		}
	}
}
