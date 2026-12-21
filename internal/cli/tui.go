package cli

import (
	"bytes"
	"os"

	"golang.org/x/term"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/brief"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/launcher"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/registry"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/tui"
)

// useTUI reports whether `hopback` should run the full-screen interface:
// both stdin and stdout are terminals and --plain wasn't given.
func (a *App) useTUI() bool {
	if a.plain {
		return false
	}
	in, ok := a.In.(*os.File)
	if !ok {
		return false
	}
	out, ok := a.Out.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}

// runTUIProgram runs the TUI; tests replace it, since the real one needs a
// terminal.
var runTUIProgram = func(src tui.Source, inProject bool, opts tui.Options) (tui.Result, error) {
	return tui.Run(src, inProject, opts)
}

// runTUI shows the TUI and runs the session action chosen in it. When the
// session ends it reopens the TUI on that project, with the follow-up
// (the concierge after a park, building the task a concierge picked)
// preselected and any notice in the status line.
func (a *App) runTUI(inProject bool) error {
	src := newTUISource(a)
	opts := tui.Options{Icons: tui.IconSet(a.Env("HOPBACK_ICONS"))}
	for {
		res, err := runTUIProgram(src, inProject, opts)
		if err != nil {
			return err
		}
		mn, ok := src.menus[res.ProjectKey]
		if res.Action < 0 || !ok || res.Action >= len(mn.items) {
			return nil
		}
		pc := src.pcs[res.ProjectKey]
		clear(src.follow)
		out, err := mn.items[res.Action].run()
		if err != nil {
			return err
		}
		f, err := a.followUp(pc, out)
		if err != nil {
			return err
		}
		src.follow[res.ProjectKey] = f
		opts.Return = &tui.Return{Key: res.ProjectKey, Notice: f.notice, Warn: f.warn}
	}
}

// tuiSource gives the TUI the same core calls the CLI commands use. Key ""
// is the project in the working directory; any other key is a registry ID.
type tuiSource struct {
	a      *App
	pcs    map[string]*projectCtx
	menus  map[string]menu
	follow map[string]followUp // the follow-up to preselect, after a session
}

func newTUISource(a *App) *tuiSource {
	return &tuiSource{a: a, pcs: map[string]*projectCtx{}, menus: map[string]menu{}, follow: map[string]followUp{}}
}

func (s *tuiSource) ctx(key string) (*projectCtx, error) {
	if pc := s.pcs[key]; pc != nil {
		if _, err := pc.Sessions.Reconcile(); err != nil {
			return nil, err
		}
		return pc, nil
	}
	pc, err := s.a.openHuman(key)
	if err != nil {
		return nil, err
	}
	s.pcs[key] = pc
	return pc, nil
}

func (s *tuiSource) Projects() ([]tui.ProjectRow, error) {
	entries, err := registry.Load(s.a.Home)
	if err != nil {
		return nil, err
	}
	rows := make([]tui.ProjectRow, 0, len(entries))
	for _, e := range entries {
		r := tui.ProjectRow{Key: e.ID, Name: e.Name}
		switch sum, err := s.a.summarize(e); {
		case missing(e):
			r.Missing = true
		case err != nil:
			r.Err = err.Error()
		default:
			r.Status, r.LastWorked, r.Headline = string(sum.Status), sum.LastWorked, sum.Headline
			r.Open, r.Review = sum.Open, sum.NeedsReview
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func (s *tuiSource) Load(key string) (tui.ProjectView, error) {
	pc, err := s.ctx(key)
	if err != nil {
		return tui.ProjectView{}, err
	}
	pc.Prefs, err = s.a.preferences(pc.Store.Project.ID)
	if err != nil {
		return tui.ProjectView{}, err
	}
	mn, err := s.a.menuFor(pc)
	if err != nil {
		return tui.ProjectView{}, err
	}
	if f, ok := s.follow[key]; ok {
		mn = s.a.preselect(pc, mn, f)
	}
	s.menus[key] = mn
	var buf bytes.Buffer
	brief.Render(&buf, mn.brief)
	v := tui.ProjectView{ID: pc.Store.Project.ID, Name: pc.Store.Project.Name, Brief: buf.String(),
		Prefs: pc.Prefs, Agent: s.a.adapter(pc.Prefs.Harness).DisplayName(), Snapshot: mn.in.Snapshot, Default: mn.def}
	for _, it := range mn.items {
		v.Actions = append(v.Actions, tui.Action{Label: it.label, Kind: it.kind})
	}
	return v, nil
}

// Apply writes as the developer: agent "human", no session (D-6).
func (s *tuiSource) Apply(key string, ops ...store.Op) error {
	pc, err := s.ctx(key)
	if err != nil {
		return err
	}
	_, err = pc.Store.Apply(model.Attribution{Agent: model.HumanAgent}, ops...)
	return err
}

// preselect makes the follow-up the menu's default. Building a task the
// concierge picked gets its own action when the usual build action would
// continue a different task.
func (a *App) preselect(pc *projectCtx, mn menu, f followUp) menu {
	switch f.kind {
	case "concierge":
		for i, it := range mn.items {
			if it.kind == "concierge" {
				mn.def = i
			}
		}
	case "build":
		if obj := objective(mn.in.Snapshot); obj == nil || obj.ID != f.task.ID {
			t := f.task
			label := "Start building: " + t.ID + " " + t.Title
			if len(a.Others) > 0 {
				label += " (" + a.buildHarness(pc, t) + ")"
			}
			item := menuItem{label: label, kind: "build",
				run: func() (launcher.Outcome, error) { return a.fresh(pc, t, false) }}
			mn.items = append([]menuItem{item}, mn.items...)
		}
		mn.def = 0
	}
	return mn
}
