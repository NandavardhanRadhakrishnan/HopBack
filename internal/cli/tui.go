package cli

import (
	"bytes"
	"os"

	"golang.org/x/term"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/brief"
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
var runTUIProgram = func(src tui.Source, inProject bool, icons tui.IconSet) (tui.Result, error) {
	return tui.Run(src, inProject, tui.Options{Icons: icons})
}

// runTUI shows the TUI, then runs the session action chosen in it (if any)
// and the usual after-session prompts.
func (a *App) runTUI(inProject bool) error {
	src := newTUISource(a)
	res, err := runTUIProgram(src, inProject, tui.IconSet(a.Env("HOPBACK_ICONS")))
	if err != nil {
		return err
	}
	mn, ok := src.menus[res.ProjectKey]
	if res.Action < 0 || !ok || res.Action >= len(mn.items) {
		return nil
	}
	out, err := mn.items[res.Action].run()
	return a.afterSession(src.pcs[res.ProjectKey], out, err)
}

// tuiSource gives the TUI the same core calls the CLI commands use. Key ""
// is the project in the working directory; any other key is a registry ID.
type tuiSource struct {
	a     *App
	pcs   map[string]*projectCtx
	menus map[string]menu
}

func newTUISource(a *App) *tuiSource {
	return &tuiSource{a: a, pcs: map[string]*projectCtx{}, menus: map[string]menu{}}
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
	mn, err := s.a.menuFor(pc)
	if err != nil {
		return tui.ProjectView{}, err
	}
	s.menus[key] = mn
	var buf bytes.Buffer
	brief.Render(&buf, mn.brief)
	v := tui.ProjectView{ID: pc.Store.Project.ID, Name: pc.Store.Project.Name, Brief: buf.String(),
		Snapshot: mn.in.Snapshot, Default: mn.def}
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
