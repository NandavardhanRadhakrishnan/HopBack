package cli

import (
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/tui"
)

func TestTUISource_LoadMatchesPlainMenu(t *testing.T) {
	app, _, _ := newApp(t, nil)
	seedMidFeature(t, app)
	v, err := newTUISource(app).Load("")
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "Docslet" || len(v.Actions) != 2 || !strings.HasPrefix(v.Actions[0].Label, "Continue building: T-1") ||
		v.Actions[0].Kind != "build" || v.Actions[1] != (tui.Action{Label: "Talk to the concierge", Kind: "concierge"}) || v.Default != 0 {
		t.Fatalf("view = %+v", v)
	}
	if !strings.Contains(v.Brief, "Auth is half done.") || len(v.Snapshot.Backlog.Items) != 1 {
		t.Fatalf("brief = %q", v.Brief)
	}
}

func TestTUISource_ProjectsUsesRegistry(t *testing.T) {
	app, _, _ := newApp(t, nil)
	seedMidFeature(t, app)
	rows, err := newTUISource(app).Projects()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Docslet" || rows[0].Open != 1 || rows[0].Key == "" || rows[0].Missing {
		t.Fatalf("rows = %+v", rows)
	}
	src := newTUISource(app)
	v, err := src.Load(rows[0].Key)
	if err != nil || v.ID != rows[0].Key {
		t.Fatalf("load by registry key: %+v %v", v, err)
	}
}

func TestTUISource_ApplyIsAttributedToHuman(t *testing.T) {
	app, _, root := newApp(t, nil)
	seedMidFeature(t, app)
	done := model.TaskStatus("blocked")
	if err := newTUISource(app).Apply("", store.TaskUpdate{ID: "T-1", Status: &done}); err != nil {
		t.Fatal(err)
	}
	if got := loadTask(t, root, "T-1").Status; got != "blocked" {
		t.Fatalf("status = %s", got)
	}
	evs, err := managerFor(t, root).Store.Events()
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Type != model.EvTaskUpdated || last.Agent != "human" || last.Session != "" {
		t.Fatalf("last event = %+v", last)
	}
}

func stubTUI(t *testing.T, fn func(src tui.Source, inProject bool, opts tui.Options) (tui.Result, error)) {
	t.Helper()
	orig := runTUIProgram
	runTUIProgram = fn
	t.Cleanup(func() { runTUIProgram = orig })
}

// tuiRun is one TUI showing as the stub saw it.
type tuiRun struct {
	ret  *tui.Return
	view tui.ProjectView
}

// stubTUIPicks stubs a TUI that opens the project (or the one it returns
// to), records what it showed, and picks the actions in picks in turn
// (-2 picks the view's default); it quits once picks run out.
func stubTUIPicks(t *testing.T, picks ...int) *[]tuiRun {
	t.Helper()
	var runs []tuiRun
	stubTUI(t, func(src tui.Source, inProject bool, opts tui.Options) (tui.Result, error) {
		key := ""
		if opts.Return != nil {
			key = opts.Return.Key
		}
		v, err := src.Load(key)
		if err != nil {
			return tui.Result{}, err
		}
		runs = append(runs, tuiRun{ret: opts.Return, view: v})
		if len(runs) > len(picks) {
			return tui.Result{Action: -1}, nil
		}
		pick := picks[len(runs)-1]
		if pick == -2 {
			pick = v.Default
		}
		return tui.Result{ProjectKey: key, Action: pick}, nil
	})
	return &runs
}

func TestRunTUI_ParkReturnsToTUIWithConciergePreselected(t *testing.T) {
	app, f, _ := newApp(t, nil)
	f.Scenarios = []string{"park"}
	seedMidFeature(t, app)
	runs := stubTUIPicks(t, 0)
	var out strings.Builder
	app.In, app.Out, app.Err = strings.NewReader(""), &out, &out
	if err := app.runTUI(true); err != nil {
		t.Fatal(err)
	}
	if len(f.Specs) != 1 || f.Specs[0].Role != "build" || !strings.Contains(f.Specs[0].OpeningPrompt, "T-1") {
		t.Fatalf("specs = %+v", f.Specs)
	}
	if strings.Contains(out.String(), "[Y/n]") {
		t.Fatalf("plain prompt shown under the TUI: %s", out.String())
	}
	if len(*runs) != 2 {
		t.Fatalf("TUI shown %d times, want 2", len(*runs))
	}
	r := (*runs)[1]
	if r.ret == nil || r.ret.Key != "" || r.ret.Warn || !strings.Contains(r.ret.Notice, "Parked.") {
		t.Fatalf("return = %+v", r.ret)
	}
	if r.view.Actions[r.view.Default].Kind != "concierge" {
		t.Fatalf("default = %d in %+v", r.view.Default, r.view.Actions)
	}
}

func TestRunTUI_ParkConciergeBuildLoop(t *testing.T) {
	app, f, _ := newApp(t, nil)
	f.Scenarios = []string{"park", "next", "exit"}
	seedMidFeature(t, app)
	runs := stubTUIPicks(t, -2, -2, -2)
	var out strings.Builder
	app.In, app.Out, app.Err = strings.NewReader(""), &out, &out
	if err := app.runTUI(true); err != nil {
		t.Fatal(err)
	}
	if len(f.Specs) != 3 || f.Specs[0].Role != "build" || f.Specs[1].Role != "concierge" || f.Specs[2].Role != "build" ||
		!strings.Contains(f.Specs[2].OpeningPrompt, "T-1") {
		t.Fatalf("specs = %+v", f.Specs)
	}
	if len(*runs) != 4 {
		t.Fatalf("TUI shown %d times, want 4", len(*runs))
	}
	afterConcierge := (*runs)[2]
	if !strings.Contains(afterConcierge.ret.Notice, "The concierge picked T-1 Auth") ||
		afterConcierge.view.Actions[afterConcierge.view.Default].Kind != "build" {
		t.Fatalf("after concierge: %+v %+v", afterConcierge.ret, afterConcierge.view)
	}
	last := (*runs)[3].ret
	if last == nil || !last.Warn || !strings.Contains(last.Notice, "Session ended without a handoff") {
		t.Fatalf("after unparked build: %+v", last)
	}
	if strings.Contains(out.String(), "Session ended without a handoff") {
		t.Fatal("notice printed outside the TUI")
	}
}

func TestPreselect_ConciergePickDifferentFromCurrentFeature(t *testing.T) {
	app, _, _ := newApp(t, nil)
	seedMidFeature(t, app)
	if _, e, code := run(app, "", "task", "add", "--title", "Billing", "--origin", "user"); code != 0 {
		t.Fatal(e)
	}
	src := newTUISource(app)
	pc, err := src.ctx("")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := pc.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	src.follow[""] = followUp{kind: "build", task: findTask(snap.Backlog.Items, "T-2")}
	v, err := src.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if v.Default != 0 || v.Actions[0].Label != "Start building: T-2 Billing" || !strings.HasPrefix(v.Actions[1].Label, "Continue building: T-1") {
		t.Fatalf("actions = %+v default %d", v.Actions, v.Default)
	}
}

func TestRunTUI_QuitLaunchesNothing(t *testing.T) {
	app, f, _ := newApp(t, nil)
	stubTUI(t, func(tui.Source, bool, tui.Options) (tui.Result, error) { return tui.Result{Action: -1}, nil })
	if err := app.runTUI(true); err != nil {
		t.Fatal(err)
	}
	if len(f.Specs) != 0 {
		t.Fatal("quit launched a session")
	}
}

func TestPlainFlag(t *testing.T) {
	app, f, _ := newApp(t, nil)
	if _, e, code := run(app, "q\n", "--plain"); code != 0 || len(f.Specs) != 0 {
		t.Fatal(e)
	}
	if app.useTUI() {
		t.Fatal("useTUI must be false when stdin/stdout aren't terminals")
	}
}
