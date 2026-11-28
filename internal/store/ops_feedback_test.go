package store

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

func loadFeedback(t *testing.T, st *Store, id string) model.Feedback {
	t.Helper()
	s, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range s.Feedback.Items {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no feedback %s", id)
	return model.Feedback{}
}

func TestFeedbackAdd_DefaultsAndAttribution(t *testing.T) {
	st := newStore(t)
	addTasks(t, st, "Export")
	res, err := st.Apply(attr, FeedbackAdd{Type: "bug", Text: "  Export drops the last row  ", About: []string{"T-1"}})
	if err != nil {
		t.Fatal(err)
	}
	f := loadFeedback(t, st, "F-1")
	if res.Created[0] != "F-1" || f.Status != "raised" || f.Text != "Export drops the last row" || f.About[0] != "T-1" ||
		f.SourceSession != "s1" || f.RecordedBy != "fake-agent" || !f.CreatedAt.Equal(fixed) || !f.IsOpen() {
		t.Fatal(res, f)
	}
	if res.Events[0].Type != model.EvFeedbackRecorded || res.Events[0].Data["feedback_id"] != "F-1" {
		t.Fatal(res.Events)
	}
}

func TestFeedbackAdd_Validation(t *testing.T) {
	st := newStore(t)
	for _, op := range []FeedbackAdd{
		{Type: "bug"},                  // no text
		{Type: "complaint", Text: "x"}, // bad type
		{Text: "x"},                    // no type
		{Type: "bug", Text: "x", About: []string{"T-9"}},  // unknown task
		{Type: "question", Text: "x", Status: "answered"}, // answered without answer
		{Type: "bug", Text: "x", Status: "dismissed"},     // dismissed without note
		{Type: "bug", Text: "x", Status: "converted"},     // converted only via links
		{Type: "bug", Text: "x", Status: "closed"},        // bad status
	} {
		if _, err := st.Apply(attr, op); err == nil {
			t.Fatalf("accepted %+v", op)
		}
	}
	if _, err := os.Stat(st.Path("feedback.json")); err != nil {
		t.Fatal("init should create feedback.json:", err)
	}
	s, _ := st.Load()
	if len(s.Feedback.Items) != 0 {
		t.Fatal(s.Feedback)
	}
}

func TestFeedbackAdd_AnsweredQuestionInOneStep(t *testing.T) {
	st := newStore(t)
	ok(t)(st.Apply(attr, FeedbackAdd{Type: "question", Text: "Does park commit?", Status: "answered", Answer: "No, it only writes .hopback/."}))
	f := loadFeedback(t, st, "F-1")
	if f.Status != "answered" || f.Answer == "" || f.IsOpen() {
		t.Fatal(f)
	}
}

func TestFeedbackUpdate_ConvertedToAppendsAndSetsStatus(t *testing.T) {
	st := newStore(t)
	addTasks(t, st, "A", "B")
	ok(t)(st.Apply(attr, DecisionAdd{Title: "Q"}))
	ok(t)(st.Apply(attr, FeedbackAdd{Type: "request", Text: "CSV export"}))
	ok(t)(st.Apply(attr, FeedbackUpdate{ID: "F-1", ConvertedTo: []string{"T-2"}}))
	ok(t)(st.Apply(attr, FeedbackUpdate{ID: "F-1", ConvertedTo: []string{"D-1", "T-2"}}))
	f := loadFeedback(t, st, "F-1")
	if f.Status != "converted" || !slices.Equal(f.ConvertedTo, []string{"T-2", "D-1"}) {
		t.Fatal(f)
	}
	for _, op := range []FeedbackUpdate{
		{ID: "F-1", ConvertedTo: []string{"T-9"}},
		{ID: "F-1", ConvertedTo: []string{"X-1"}},
		{ID: "F-9", Note: new(string)},
		{ID: "F-1"},
	} {
		if _, err := st.Apply(attr, op); err == nil {
			t.Fatalf("accepted %+v", op)
		}
	}
}

func TestFeedbackUpdate_StatusRules(t *testing.T) {
	st := newStore(t)
	ok(t)(st.Apply(attr, FeedbackAdd{Type: "question", Text: "Why?"}))
	str := func(s string) *string { return &s }
	st2 := func(s model.FeedbackStatus) *model.FeedbackStatus { return &s }
	if _, err := st.Apply(attr, FeedbackUpdate{ID: "F-1", Status: st2("answered")}); err == nil || !strings.Contains(err.Error(), "answer") {
		t.Fatal("answered without answer", err)
	}
	if _, err := st.Apply(attr, FeedbackUpdate{ID: "F-1", Status: st2("converted")}); err == nil {
		t.Fatal("converted without links")
	}
	ok(t)(st.Apply(attr, FeedbackUpdate{ID: "F-1", Status: st2("answered"), Answer: str("Because.")}))
	ok(t)(st.Apply(attr, FeedbackUpdate{ID: "F-1", Status: st2("dismissed"), Note: str("Withdrawn.")}))
	f := loadFeedback(t, st, "F-1")
	if f.Status != "dismissed" || f.Note != "Withdrawn." || f.Answer != "Because." {
		t.Fatal(f)
	}
	ok(t)(st.Apply(attr, FeedbackUpdate{ID: "F-1", Status: st2("raised")}))
	if !loadFeedback(t, st, "F-1").IsOpen() {
		t.Fatal("reopen")
	}
}

func TestFromFeedback_TaskAndDecisionConvertAtomically(t *testing.T) {
	st := newStore(t)
	ok(t)(st.Apply(attr, FeedbackAdd{Type: "bug", Text: "Login loops"}))
	res, err := st.Apply(attr, TaskAdd{Title: "Fix login loop", Type: "bug", Origin: "user", FromFeedback: "F-1"})
	if err != nil {
		t.Fatal(err)
	}
	ok(t)(st.Apply(attr, DecisionAdd{Title: "Keep the redirect?", FromFeedback: "F-1"}))
	f := loadFeedback(t, st, "F-1")
	if res.Created[0] != "T-1" || f.Status != "converted" || !slices.Equal(f.ConvertedTo, []string{"T-1", "D-1"}) {
		t.Fatal(f)
	}
	// Unknown feedback rejects the whole op: no task is created.
	if _, err := st.Apply(attr, TaskAdd{Title: "Y", Origin: "user", FromFeedback: "F-7"}); err == nil {
		t.Fatal("accepted unknown feedback")
	}
	s, _ := st.Load()
	if len(s.Backlog.Items) != 1 {
		t.Fatal(s.Backlog.Items)
	}
}

func TestLoad_MissingFeedbackFileIsEmpty(t *testing.T) {
	st := newStore(t)
	if err := os.Remove(st.Path("feedback.json")); err != nil {
		t.Fatal(err)
	}
	s, err := st.Load()
	if err != nil || len(s.Feedback.Items) != 0 {
		t.Fatal(s.Feedback, err)
	}
	ok(t)(st.Apply(attr, FeedbackAdd{Type: "request", Text: "Dark mode"}))
	if f := loadFeedback(t, st, "F-1"); f.Text != "Dark mode" {
		t.Fatal(f)
	}
	s, _ = st.Load()
	if s.Feedback.SchemaVersion != model.SchemaVersion {
		t.Fatal(s.Feedback.SchemaVersion)
	}
}

func TestBatch_FeedbackOps(t *testing.T) {
	st := newStore(t)
	ops, err := DecodeBatch(strings.NewReader(`[
		{"op": "feedback_add", "type": "bug", "text": "Crash on save"},
		{"op": "task_add", "title": "Fix crash", "origin": "user", "from_feedback": "F-1"},
		{"op": "feedback_add", "type": "question", "text": "Is it saved?"},
		{"op": "feedback_update", "id": "F-2", "status": "answered", "answer": "Yes."}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	ok(t)(st.Apply(attr, ops...))
	if f := loadFeedback(t, st, "F-1"); f.Status != "converted" || f.ConvertedTo[0] != "T-1" {
		t.Fatal(f)
	}
	if f := loadFeedback(t, st, "F-2"); f.Status != "answered" {
		t.Fatal(f)
	}
}
