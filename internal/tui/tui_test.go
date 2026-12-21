package tui

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/project"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
)

// storeSource is a Source over one real project store, so the TUI's writes
// go through the actual store operations.
type storeSource struct {
	st       *store.Store
	attrs    []model.Attribution
	applies  int
	failNext error
}

func (s *storeSource) Projects() ([]ProjectRow, error) {
	return []ProjectRow{
		{Key: "p1", Name: "alpha", Status: "active"},
		{Key: "p2", Name: "beta", Missing: true},
		{Key: "p3", Name: "gamma"},
	}, nil
}

func (s *storeSource) Load(key string) (ProjectView, error) {
	snap, err := s.st.Load()
	if err != nil {
		return ProjectView{}, err
	}
	return ProjectView{ID: "p1", Name: "alpha", Brief: "alpha · status brief\n\nBOTTOM LINE\n  All good.",
		Snapshot: snap, Actions: []Action{{Label: "Start building", Kind: "build"}, {Label: "Talk to the concierge", Kind: "concierge"}}, Default: 1}, nil
}

func (s *storeSource) Apply(key string, ops ...store.Op) error {
	if s.failNext != nil {
		err := s.failNext
		s.failNext = nil
		return err
	}
	s.applies++
	attr := model.Attribution{Agent: model.HumanAgent}
	s.attrs = append(s.attrs, attr)
	_, err := s.st.Apply(attr, ops...)
	return err
}

func newSource(t *testing.T, tasks ...string) *storeSource {
	t.Helper()
	root := t.TempDir()
	if _, _, err := project.Init(root, project.InitOptions{Name: "alpha"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var ops []store.Op
	for _, title := range tasks {
		ops = append(ops, store.TaskAdd{Title: title, Origin: "user"})
	}
	if len(ops) > 0 {
		if _, err := st.Apply(model.Attribution{Agent: "test"}, ops...); err != nil {
			t.Fatal(err)
		}
	}
	return &storeSource{st: st}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// press sends keys and reports whether the last one asked to quit.
func press(m *Model, keys ...string) (quit bool) {
	for _, k := range keys {
		_, cmd := m.Update(key(k))
		quit = cmd != nil && isQuit(cmd)
	}
	return quit
}

func isQuit(cmd tea.Cmd) bool {
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func ranked(t *testing.T, st *store.Store) []string {
	t.Helper()
	snap, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	items := snap.Backlog.Items
	sort.Slice(items, func(i, j int) bool { return items[i].Rank < items[j].Rank })
	var ids []string
	for _, x := range items {
		ids = append(ids, x.ID)
	}
	return ids
}

func task(t *testing.T, st *store.Store, id string) model.Task {
	t.Helper()
	snap, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range snap.Backlog.Items {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("no task %s", id)
	return model.Task{}
}

func TestPicker_FilterAndOpen(t *testing.T) {
	src := newSource(t)
	m, err := New(src, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v := m.View(); !strings.Contains(v, "alpha") || !strings.Contains(v, "missing") {
		t.Fatalf("picker view:\n%s", v)
	}
	press(m, "/", "g", "a")
	if rows := m.visibleRows(); len(rows) != 1 || rows[0].Name != "gamma" {
		t.Fatalf("filter rows = %+v", rows)
	}
	press(m, "esc") // clears the filter
	if len(m.visibleRows()) != 3 {
		t.Fatal("esc while filtering should clear the filter")
	}
	press(m, "down", "enter") // beta is missing: stays on the picker
	if m.screen != scrPicker || !strings.Contains(m.status, "missing") {
		t.Fatalf("opening a missing project: screen=%v status=%q", m.screen, m.status)
	}
	press(m, "up", "enter")
	if m.screen != scrProject || m.key != "p1" {
		t.Fatalf("screen=%v key=%q", m.screen, m.key)
	}
	press(m, "esc")
	if m.screen != scrPicker || m.pickCur != 0 {
		t.Fatalf("esc from project should return to the picker on that project, got screen=%v cur=%d", m.screen, m.pickCur)
	}
	if !press(m, "q") || m.Result().Action != -1 {
		t.Fatal("q should quit with no action")
	}
}

func TestBrief_ChooseAction(t *testing.T) {
	m, err := New(newSource(t), true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if m.actCur != 1 {
		t.Fatalf("cursor should start on the default action, got %d", m.actCur)
	}
	if v := m.View(); !strings.Contains(v, "All good.") || !strings.Contains(v, "▌   Talk to the concierge") {
		t.Fatalf("brief view:\n%s", v)
	}
	if !press(m, "up", "enter") {
		t.Fatal("enter on an action should quit the TUI")
	}
	if r := m.Result(); r.ProjectKey != "" || r.Action != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestReturn_OpensProjectWithNotice(t *testing.T) {
	// Started from the picker; the session was in p3. The TUI comes back on p3.
	m, err := New(newSource(t), false, Options{Return: &Return{Key: "p3", Notice: "Parked. Press enter to talk to the concierge."}})
	if err != nil {
		t.Fatal(err)
	}
	if m.screen != scrProject || m.key != "p3" || m.tab != tabBrief || m.actCur != 1 {
		t.Fatalf("screen=%v key=%q tab=%v cur=%d", m.screen, m.key, m.tab, m.actCur)
	}
	if v := m.View(); !strings.Contains(v, "Parked. Press enter") || m.statusErr {
		t.Fatalf("notice missing or shown as an error:\n%s", v)
	}
	if !press(m, "enter") || m.Result() != (Result{ProjectKey: "p3", Action: 1}) {
		t.Fatalf("enter should take the preselected action, got %+v", m.Result())
	}
	w, _ := New(newSource(t), true, Options{Return: &Return{Key: "", Notice: "Session ended without a handoff.", Warn: true}})
	if !w.statusErr || !strings.Contains(w.View(), "Session ended without a handoff.") {
		t.Fatal("a warning notice should show as a warning")
	}
	press(w, "esc")
	if w.screen != scrPicker {
		t.Fatal("esc should still lead to the picker")
	}
}

func TestBacklog_StatusAndPriorityWriteThroughStore(t *testing.T) {
	src := newSource(t, "one", "two")
	m, _ := New(src, true, Options{})
	press(m, "2", "down", "s")
	if m.choice == nil || m.choice.options[m.choice.cur] != "planned" {
		t.Fatalf("status picker should open on the current status: %+v", m.choice)
	}
	press(m, "down", "enter") // planned -> in_progress
	if got := task(t, src.st, "T-2").Status; got != "in_progress" {
		t.Fatalf("T-2 status = %s", got)
	}
	press(m, "p", "enter") // unchanged priority: no write
	if src.applies != 1 {
		t.Fatalf("applies = %d, want 1 (no write for an unchanged value)", src.applies)
	}
	press(m, "p", "up", "enter")
	if got := task(t, src.st, "T-2").Priority; got != "high" {
		t.Fatalf("T-2 priority = %s", got)
	}
	evs, err := src.st.Events()
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Type != model.EvTaskUpdated || last.Agent != model.HumanAgent || last.Session != "" {
		t.Fatalf("last event = %+v, want task_updated by human with no session", last)
	}
}

func TestBacklog_CompletedTaskLeavesOpenList(t *testing.T) {
	src := newSource(t, "one", "two")
	m, _ := New(src, true, Options{})
	press(m, "2", "s", "down", "down", "down", "enter") // T-1 -> completed
	if got := task(t, src.st, "T-1").Status; got != "completed" {
		t.Fatalf("T-1 status = %s", got)
	}
	if ts := m.tasks(); len(ts) != 1 || ts[0].ID != "T-2" {
		t.Fatalf("open list = %v", ts)
	}
	press(m, "a")
	if len(m.tasks()) != 2 {
		t.Fatal("a should show completed tasks")
	}
}

func TestBacklog_GrabAndDrop(t *testing.T) {
	src := newSource(t, "one", "two", "three", "four")
	m, _ := New(src, true, Options{})
	press(m, "2", "down", "down", "space", "up", "up")
	if src.applies != 0 {
		t.Fatal("moving a grabbed task must not write until it is dropped")
	}
	if ids := idsOf(m.tasks()); !slices.Equal(ids, []string{"T-3", "T-1", "T-2", "T-4"}) {
		t.Fatalf("grab order = %v", ids)
	}
	press(m, "enter")
	if src.applies != 1 {
		t.Fatalf("drop should write once, got %d", src.applies)
	}
	if got := ranked(t, src.st); !slices.Equal(got, []string{"T-3", "T-1", "T-2", "T-4"}) {
		t.Fatalf("ranked = %v", got)
	}
	if m.cur[tabBacklog] != 0 {
		t.Fatalf("cursor should follow the dropped task, at %d", m.cur[tabBacklog])
	}
	// esc cancels a move without writing.
	press(m, "space", "down", "esc")
	if src.applies != 1 || !slices.Equal(ranked(t, src.st), []string{"T-3", "T-1", "T-2", "T-4"}) {
		t.Fatal("esc should cancel the move without writing")
	}
	// dropping in place writes nothing.
	press(m, "space", "enter")
	if src.applies != 1 {
		t.Fatal("dropping in place should not write")
	}
}

func TestBacklog_DropKeepsHiddenTasksInPlace(t *testing.T) {
	src := newSource(t, "one", "two", "three", "four")
	done := model.TaskStatus("completed")
	if _, err := src.st.Apply(model.Attribution{Agent: "test"}, store.TaskUpdate{ID: "T-2", Status: &done}); err != nil {
		t.Fatal(err)
	}
	m, _ := New(src, true, Options{})
	// Open list: T-1 T-3 T-4. Move T-4 above T-3.
	press(m, "2", "down", "down", "space", "up", "enter")
	if got := ranked(t, src.st); !slices.Equal(got, []string{"T-1", "T-2", "T-4", "T-3"}) {
		t.Fatalf("ranked = %v, want the completed T-2 kept in its place", got)
	}
}

func TestBacklog_ApplyErrorShowsOnStatusLine(t *testing.T) {
	src := newSource(t, "one")
	src.failNext = errors.New("lock held")
	m, _ := New(src, true, Options{})
	press(m, "2", "s", "down", "enter")
	if !m.statusErr || !strings.Contains(m.status, "lock held") {
		t.Fatalf("status = %q err=%v", m.status, m.statusErr)
	}
	if m.screen != scrProject {
		t.Fatal("an error must not leave the screen")
	}
}

func TestDecisionsAndFeedback_ListsAndDetail(t *testing.T) {
	src := newSource(t)
	_, err := src.st.Apply(model.Attribution{Agent: "test"},
		store.DecisionAdd{Title: "Which DB?", Options: []model.Option{{Name: "SQLite", Tradeoffs: "embedded"}}},
		store.DecisionAdd{Title: "Old call", Decision: "yes", Rationale: "because"},
		store.FeedbackAdd{Type: "bug", Text: "export drops a row"},
	)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := New(src, true, Options{})
	press(m, "3")
	if ds := m.decisions(); len(ds) != 1 || ds[0].Title != "Which DB?" {
		t.Fatalf("open decisions = %+v", ds)
	}
	press(m, "enter")
	if v := m.View(); !strings.Contains(v, "SQLite: embedded") {
		t.Fatalf("decision detail:\n%s", v)
	}
	press(m, "esc", "a")
	if len(m.decisions()) != 2 {
		t.Fatal("a should show decided decisions")
	}
	press(m, "tab", "enter")
	if v := m.View(); !strings.Contains(v, "export drops a row") || !strings.Contains(v, "In their words") {
		t.Fatalf("feedback detail:\n%s", v)
	}
	if src.applies != 0 {
		t.Fatal("decision and feedback views are read-only")
	}
}

func TestWrap(t *testing.T) {
	got := wrap("  Stopped at:  the quick brown fox jumps", 20)
	want := []string{"  Stopped at: the", "  quick brown fox", "  jumps"}
	if !slices.Equal(got, want) {
		t.Fatalf("wrap = %q", got)
	}
	got = wrap("  Stopped at:  the quick brown fox jumps over the lazy dog", 40)
	want = []string{"  Stopped at:  the quick brown fox jumps", "               over the lazy dog"}
	if !slices.Equal(got, want) {
		t.Fatalf("wrap = %q", got)
	}
	if got := wrap("short  line", 40); !slices.Equal(got, []string{"short  line"}) {
		t.Fatalf("a line that fits must be kept as is, got %q", got)
	}
}

func idsOf(ts []model.Task) []string {
	var ids []string
	for _, x := range ts {
		ids = append(ids, x.ID)
	}
	return ids
}

func TestIcons_ASCIIHasNoSymbols(t *testing.T) {
	src := newSource(t, "one")
	for _, set := range []IconSet{IconsASCII, IconsUnicode} {
		m, err := New(src, true, Options{Icons: set})
		if err != nil {
			t.Fatal(err)
		}
		for _, keys := range [][]string{nil, {"2"}, {"2", "s"}} {
			press(m, keys...)
			for _, r := range m.View() {
				if r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 {
					t.Fatalf("%s icons: Nerd Font glyph %U in view after %v", set, r, keys)
				}
			}
			press(m, "esc")
		}
	}
	if ParseIcons("") != IconsNerd || ParseIcons(" Unicode ") != IconsUnicode || ParseIcons("bogus") != IconsNerd {
		t.Fatal("ParseIcons")
	}
}

func TestWordmark_RowsAreFullWidth(t *testing.T) {
	for i, row := range wordmark {
		if n := len([]rune(row)); n != wordmarkWidth {
			t.Fatalf("row %d is %d cells, want %d", i, n, wordmarkWidth)
		}
	}
	for i, row := range renderWordmark() {
		if got := ansi.Strip(row); got != wordmark[i] {
			t.Fatalf("rendered row %d = %q, want %q", i, got, wordmark[i])
		}
	}
}
