package cli

import (
	"bufio"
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

func stubTUI(t *testing.T, fn func(src tui.Source, inProject bool, icons tui.IconSet) (tui.Result, error)) {
	t.Helper()
	orig := runTUIProgram
	runTUIProgram = fn
	t.Cleanup(func() { runTUIProgram = orig })
}

func TestRunTUI_ChosenActionLaunches(t *testing.T) {
	app, f, _ := newApp(t, nil)
	f.Scenarios = []string{"park"}
	seedMidFeature(t, app)
	stubTUI(t, func(src tui.Source, inProject bool, _ tui.IconSet) (tui.Result, error) {
		if !inProject {
			t.Error("started inside the project")
		}
		if _, err := src.Load(""); err != nil {
			return tui.Result{}, err
		}
		return tui.Result{ProjectKey: "", Action: 0}, nil
	})
	var out strings.Builder
	app.In, app.Out, app.Err = strings.NewReader(""), &out, &out
	app.in = bufio.NewReader(strings.NewReader("n\n")) // decline the concierge after parking
	if err := app.runTUI(true); err != nil {
		t.Fatal(err)
	}
	if len(f.Specs) != 1 || f.Specs[0].Role != "build" || !strings.Contains(f.Specs[0].OpeningPrompt, "T-1") {
		t.Fatalf("specs = %+v", f.Specs)
	}
	if !strings.Contains(out.String(), "Parked. Talk to the concierge") {
		t.Fatalf("after-session prompt missing: %s", out.String())
	}
}

func TestRunTUI_QuitLaunchesNothing(t *testing.T) {
	app, f, _ := newApp(t, nil)
	stubTUI(t, func(tui.Source, bool, tui.IconSet) (tui.Result, error) { return tui.Result{Action: -1}, nil })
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
