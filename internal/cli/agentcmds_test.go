package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

func TestTaskAddAndList(t *testing.T) {
	app, _, _ := newApp(t, nil)
	if out, e, code := run(app, "", "task", "add", "--title", "Auth", "--origin", "user"); code != 0 || out != "T-1\n" {
		t.Fatal(out, e)
	}
	out, _, _ := run(app, "", "task", "list", "--json")
	var ts []model.Task
	json.Unmarshal([]byte(out), &ts)
	if len(ts) != 1 || ts[0].Title != "Auth" || ts[0].Origin != "user_requested" {
		t.Fatal(out)
	}
}

func TestTaskAdd_InvalidType(t *testing.T) {
	app, _, _ := newApp(t, nil)
	out, errOut, code := run(app, "", "task", "add", "--title", "X", "--origin", "user", "--type", "chore")
	if code != 1 || out != "" || !strings.Contains(errOut, "chore") || !strings.Contains(errOut, "feature") {
		t.Fatal(code, errOut)
	}
}

func TestTaskUpdate_OnlyChangedFlags(t *testing.T) {
	app, _, root := newApp(t, nil)
	run(app, "", "task", "add", "--title", "Auth", "--origin", "user")
	if _, e, code := run(app, "", "task", "update", "T-1", "--status", "completed"); code != 0 {
		t.Fatal(e)
	}
	it := loadTask(t, root, "T-1")
	if it.Status != "completed" || it.Title != "Auth" || it.Priority != "medium" {
		t.Fatal(it)
	}
}

func TestDecisionAddOptions(t *testing.T) {
	app, _, root := newApp(t, nil)
	if _, e, code := run(app, "", "decision", "add", "--title", "Store diffs?", "--option", "full: simple, more disk", "--option", "diffs: compact"); code != 0 {
		t.Fatal(e)
	}
	d := loadDecision(t, root, "D-1")
	if d.Status != "open" || d.Options[0] != (model.Option{Name: "full", Tradeoffs: "simple, more disk"}) || len(d.Options) != 2 {
		t.Fatal(d)
	}
}

func TestArchitectureChangeCLI(t *testing.T) {
	app, _, root := newApp(t, nil)
	run(app, "", "task", "add", "--title", "API", "--origin", "user")
	if _, e, code := run(app, "", "architecture", "change", "--summary", "Auth moved", "--affects", "T-1"); code != 0 {
		t.Fatal(e)
	}
	if loadTask(t, root, "T-1").NeedsReview == nil {
		t.Fatal("not flagged")
	}
}

func TestStateSetStdinAndStale(t *testing.T) {
	app, _, _ := newApp(t, nil)
	in := `{"mode":"between_features","bottom_line":"Auth done."}`
	if _, e, code := run(app, in, "state", "set", "--expect-revision", "0", "--file", "-"); code != 0 {
		t.Fatal(e)
	}
	out, _, _ := run(app, "", "state", "get")
	if !strings.Contains(out, `"revision": 1`) {
		t.Fatal(out)
	}
	if _, e, code := run(app, in, "state", "set", "--expect-revision", "0", "--file", "-"); code != 1 || !strings.Contains(e, "revision 1") {
		t.Fatal(e)
	}
}

func TestNextSetCLI(t *testing.T) {
	app, _, root := newApp(t, nil)
	run(app, "", "task", "add", "--title", "A", "--origin", "user")
	run(app, "", "task", "add", "--title", "B", "--origin", "user")
	if _, e, code := run(app, "", "next", "set", "T-1", "--reason", "R", "--alt", "T-2: maybe"); code != 0 {
		t.Fatal(e)
	}
	st := loadState(t, root)
	if st.RecommendedNext.TaskID != "T-1" || st.Alternatives[0] != (model.Pick{TaskID: "T-2", Reason: "maybe"}) {
		t.Fatal(st)
	}
}

func TestBatchCLI(t *testing.T) {
	app, _, root := newApp(t, nil)
	if _, e, code := run(app, `[{"op":"task_add","title":"A","origin":"user_requested"},{"op":"task_add","title":"B","origin":"agent_suggested"}]`, "batch", "--file", "-"); code != 0 {
		t.Fatal(e)
	}
	if loadTask(t, root, "T-2").Origin != "agent_suggested" {
		t.Fatal("batch not applied")
	}
}

func TestSessionParkCLI(t *testing.T) {
	app, _, _ := newApp(t, map[string]string{"FAKE_AGENT_SESSION_ID": "n1"})
	cur, _, _ := run(app, "", "session", "current")
	if !strings.Contains(cur, `"native_session_id": "n1"`) {
		t.Fatal(cur)
	}
	if _, e, code := run(app, "## Objective\nx\n", "session", "park", "--handoff-file", "-"); code != 1 || !strings.Contains(e, "handoff section: Done") {
		t.Fatal(e)
	}
	run(app, `{"mode":"between_features","bottom_line":"x"}`, "state", "set", "--expect-revision", "0", "--file", "-")
	if out, e, code := run(app, goodHandoff, "session", "park", "--handoff-file", "-"); code != 0 || !strings.HasPrefix(out, "Parked session ") {
		t.Fatal(e)
	}
}

func TestContextJSON(t *testing.T) {
	app, _, _ := newApp(t, nil)
	out, _, _ := run(app, "", "context")
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"project", "state", "open_tasks", "needs_review", "open_decisions", "latest_handoff", "latest_checkpoint", "current_session"} {
		if _, ok := m[k]; !ok {
			t.Fatal(k)
		}
	}
}

func TestWritesAttributedToDetectedSession(t *testing.T) {
	app, _, root := newApp(t, map[string]string{"FAKE_AGENT_SESSION_ID": "n1"})
	run(app, "", "task", "add", "--title", "A", "--origin", "user")
	it := loadTask(t, root, "T-1")
	if it.SourceSession == "" || it.RecordedBy != "fake-agent" {
		t.Fatal(it)
	}
}

func TestOutsideProject(t *testing.T) {
	app, _, _ := newApp(t, nil)
	app.WorkDir = t.TempDir()
	if _, e, code := run(app, "", "task", "list"); code != 1 || !strings.Contains(e, "hopback init") {
		t.Fatal(e)
	}
}

func TestStateSet_AcceptsStateGetOutput(t *testing.T) {
	app, _, root := newApp(t, nil)
	if _, e, code := run(app, `{"mode":"between_features","bottom_line":"Auth done."}`, "state", "set", "--expect-revision", "0", "--file", "-"); code != 0 {
		t.Fatal(e)
	}
	got, _, _ := run(app, "", "state", "get")
	edited := strings.Replace(got, "Auth done.", "Auth shipped.", 1)
	if _, e, code := run(app, edited, "state", "set", "--expect-revision", "1", "--file", "-"); code != 0 {
		t.Fatal(e)
	}
	if st := loadState(t, root); st.BottomLine != "Auth shipped." || st.Revision != 2 {
		t.Fatal(st)
	}
}

func TestSessionCheckpointCLI_AndContextFallback(t *testing.T) {
	app, _, root := newApp(t, map[string]string{"FAKE_AGENT_SESSION_ID": "n1"})
	if _, e, code := run(app, "## Objective\nx\n", "session", "checkpoint", "--handoff-file", "-"); code != 1 || !strings.Contains(e, "checkpoint not saved") || !strings.Contains(e, "handoff section: Done") {
		t.Fatal(e)
	}
	out, e, code := run(app, goodHandoff, "session", "checkpoint", "--handoff-file", "-")
	if code != 0 || !strings.Contains(out, "Checkpoint saved (sessions/") || !strings.Contains(out, "not parked") {
		t.Fatal(out, e)
	}
	// The checkpointing session itself doesn't see its own checkpoint as the resume point.
	ctx, _, _ := run(app, "", "context")
	if !strings.Contains(ctx, `"latest_checkpoint": null`) {
		t.Fatal(ctx)
	}
	// A later session does, once the first one is interrupted.
	m := managerFor(t, root)
	if _, err := m.Reconcile(); err != nil {
		t.Fatal(err)
	}
	app2, _, _ := newApp(t, nil)
	app2.WorkDir, app2.Env = root, func(k string) string { return map[string]string{"FAKE_AGENT_SESSION_ID": "n2"}[k] }
	ctx, _, _ = run(app2, "", "context")
	var c struct {
		LatestCheckpoint *struct {
			SessionStatus, Content, File string
		} `json:"latest_checkpoint"`
	}
	if err := json.Unmarshal([]byte(ctx), &c); err != nil || c.LatestCheckpoint == nil {
		t.Fatal(err, ctx)
	}
	if c.LatestCheckpoint.Content != goodHandoff || !strings.HasSuffix(c.LatestCheckpoint.File, ".checkpoint-1.md") {
		t.Fatal(ctx)
	}
	// Once a later session parks, the park is the resume point again.
	run(app2, `{"mode":"between_features","bottom_line":"x"}`, "state", "set", "--expect-revision", "0", "--file", "-")
	if _, e, code := run(app2, goodHandoff, "session", "park", "--handoff-file", "-"); code != 0 {
		t.Fatal(e)
	}
	app3, _, _ := newApp(t, nil)
	app3.WorkDir = root
	if ctx, _, _ = run(app3, "", "context"); !strings.Contains(ctx, `"latest_checkpoint": null`) {
		t.Fatal(ctx)
	}
}

func TestFeedbackCLI_AddConvertListContext(t *testing.T) {
	app, _, _ := newApp(t, nil)
	run(app, "", "task", "add", "--title", "Export", "--origin", "user")
	if out, e, code := run(app, "", "feedback", "add", "--type", "bug", "--text", "Export drops the last row", "--about", "T-1"); code != 0 || out != "F-1\n" {
		t.Fatal(out, e)
	}
	if out, e, code := run(app, "", "feedback", "add", "--type", "question", "--text", "CSV or XLSX?"); code != 0 || out != "F-2\n" {
		t.Fatal(out, e)
	}
	if out, e, code := run(app, "", "task", "add", "--title", "Fix last-row drop", "--type", "bug", "--origin", "user", "--from-feedback", "F-1"); code != 0 || out != "T-2\n" {
		t.Fatal(out, e)
	}
	if _, e, code := run(app, "", "feedback", "update", "F-2", "--status", "answered"); code != 1 || !strings.Contains(e, "answer") {
		t.Fatal(code, e)
	}
	out, _, _ := run(app, "", "feedback", "list")
	if out != "F-2   raised     question  CSV or XLSX?\n" {
		t.Fatalf("%q", out)
	}
	out, _, _ = run(app, "", "feedback", "list", "--all")
	if !strings.Contains(out, "F-1   converted  bug       Export drops the last row (about T-1) -> T-2\n") {
		t.Fatalf("%q", out)
	}
	out, _, _ = run(app, "", "context")
	var ctx struct {
		OpenFeedback []model.Feedback `json:"open_feedback"`
	}
	if err := json.Unmarshal([]byte(out), &ctx); err != nil || len(ctx.OpenFeedback) != 1 || ctx.OpenFeedback[0].ID != "F-2" {
		t.Fatal(out, err)
	}
	if _, e, code := run(app, "", "decision", "add", "--title", "CSV or XLSX?", "--from-feedback", "F-2"); code != 0 {
		t.Fatal(e)
	}
	out, _, _ = run(app, "", "feedback", "list", "--json")
	if out != "[]\n" {
		t.Fatalf("%q", out)
	}
}

func TestNextSetCLI_DecisionAlternative(t *testing.T) {
	app, _, root := newApp(t, nil)
	run(app, "", "task", "add", "--title", "A", "--origin", "user")
	run(app, "", "decision", "add", "--title", "Lookups?")
	if _, e, code := run(app, "", "next", "set", "T-1", "--reason", "R", "--alt", "D-1: decide first"); code != 0 {
		t.Fatal(e)
	}
	st := loadState(t, root)
	if st.Alternatives[0] != (model.Pick{DecisionID: "D-1", Reason: "decide first"}) {
		t.Fatal(st)
	}
}
