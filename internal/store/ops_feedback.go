package store

import (
	"slices"
	"strings"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

func (tx *Tx) feedback(id string) (*model.Feedback, error) {
	for i := range tx.Feedback.Items {
		if tx.Feedback.Items[i].ID == id {
			return &tx.Feedback.Items[i], nil
		}
	}
	return nil, invalid("unknown feedback %s", id)
}

// checkLinks validates converted_to targets: existing tasks or decisions.
func checkLinks(tx *Tx, ids []string) error {
	for _, id := range ids {
		switch {
		case strings.HasPrefix(id, "T-"):
			if _, err := tx.Task(id); err != nil {
				return err
			}
		case strings.HasPrefix(id, "D-"):
			if _, err := tx.decision(id); err != nil {
				return err
			}
		default:
			return invalid("converted_to must name tasks (T-n) or decisions (D-n), not %q", id)
		}
	}
	return nil
}

// checkFeedback enforces what each status needs.
func checkFeedback(f *model.Feedback) error {
	if !f.Status.Valid() {
		return enumErr("status", string(f.Status), model.FeedbackStatusValues())
	}
	switch {
	case f.Status == "answered" && strings.TrimSpace(f.Answer) == "":
		return invalid("status answered needs the answer")
	case f.Status == "dismissed" && strings.TrimSpace(f.Note) == "":
		return invalid("status dismissed needs a note saying why")
	case f.Status == "converted" && len(f.ConvertedTo) == 0:
		return invalid("status converted needs converted_to (the tasks or decisions it became)")
	}
	return nil
}

func addLinks(f *model.Feedback, ids []string) {
	for _, id := range ids {
		if !slices.Contains(f.ConvertedTo, id) {
			f.ConvertedTo = append(f.ConvertedTo, id)
		}
	}
}

// convertFeedback links feedback id to a record just created from it and
// marks the feedback converted.
func convertFeedback(tx *Tx, id, target string) error {
	f, err := tx.feedback(id)
	if err != nil {
		return err
	}
	addLinks(f, []string{target})
	f.Status, f.UpdatedAt = "converted", tx.Now
	tx.MarkFeedback()
	tx.Emit(model.EvFeedbackUpdated, map[string]any{"feedback_id": id, "status": "converted", "changes": []string{"status", "converted_to"}})
	return nil
}

// FeedbackAdd records something the developer said: a bug, a request or a
// question, in their words.
type FeedbackAdd struct {
	Type   model.FeedbackType   `json:"type"`
	Text   string               `json:"text"`
	About  []string             `json:"about,omitempty"`
	Status model.FeedbackStatus `json:"status,omitempty"`
	Answer string               `json:"answer,omitempty"`
	Note   string               `json:"note,omitempty"`
}

func (op FeedbackAdd) Apply(tx *Tx) error {
	text := strings.TrimSpace(op.Text)
	if text == "" {
		return invalid("text is required (the developer's words)")
	}
	if !op.Type.Valid() {
		return enumErr("type", string(op.Type), model.FeedbackTypeValues())
	}
	if op.Status == "" {
		op.Status = "raised"
	}
	if op.Status == "converted" {
		return invalid("status converted is set by linking: use from_feedback on task_add or decision_add, or feedback_update with converted_to")
	}
	if err := checkTasksExist(tx, op.About); err != nil {
		return err
	}
	ids := make([]string, 0, len(tx.Feedback.Items))
	for _, f := range tx.Feedback.Items {
		ids = append(ids, f.ID)
	}
	f := model.Feedback{
		ID: model.NextSeqID("F-", ids), Type: op.Type, Text: text, About: op.About, Status: op.Status,
		Answer: op.Answer, Note: op.Note, CreatedAt: tx.Now, UpdatedAt: tx.Now,
		SourceSession: tx.Attr.Session, RecordedBy: tx.Attr.Agent,
	}
	if err := checkFeedback(&f); err != nil {
		return err
	}
	tx.Feedback.SchemaVersion = model.SchemaVersion
	tx.Feedback.Items = append(tx.Feedback.Items, f)
	tx.MarkFeedback()
	tx.Emit(model.EvFeedbackRecorded, map[string]any{"feedback_id": f.ID, "type": string(f.Type), "status": string(f.Status), "text": f.Text})
	tx.created = append(tx.created, f.ID)
	return nil
}

// FeedbackUpdate changes only the fields that are set. ConvertedTo adds
// links (existing links are kept) and, unless Status is set, marks the
// feedback converted.
type FeedbackUpdate struct {
	ID          string                `json:"id"`
	Type        *model.FeedbackType   `json:"type,omitempty"`
	Text        *string               `json:"text,omitempty"`
	About       *[]string             `json:"about,omitempty"`
	Status      *model.FeedbackStatus `json:"status,omitempty"`
	Answer      *string               `json:"answer,omitempty"`
	Note        *string               `json:"note,omitempty"`
	ConvertedTo []string              `json:"converted_to,omitempty"`
}

func (op FeedbackUpdate) Apply(tx *Tx) error {
	f, err := tx.feedback(op.ID)
	if err != nil {
		return err
	}
	var changes []string
	if op.Type != nil {
		if !op.Type.Valid() {
			return enumErr("type", string(*op.Type), model.FeedbackTypeValues())
		}
		f.Type = *op.Type
		changes = append(changes, "type")
	}
	if op.Text != nil {
		text := strings.TrimSpace(*op.Text)
		if text == "" {
			return invalid("text cannot be empty")
		}
		f.Text = text
		changes = append(changes, "text")
	}
	if op.About != nil {
		if err := checkTasksExist(tx, *op.About); err != nil {
			return err
		}
		f.About = *op.About
		changes = append(changes, "about")
	}
	if op.Answer != nil {
		f.Answer = *op.Answer
		changes = append(changes, "answer")
	}
	if op.Note != nil {
		f.Note = *op.Note
		changes = append(changes, "note")
	}
	if len(op.ConvertedTo) > 0 {
		if err := checkLinks(tx, op.ConvertedTo); err != nil {
			return err
		}
		if op.Status != nil && *op.Status != "converted" {
			return invalid("converted_to marks the feedback converted; drop status %s or set it to converted", *op.Status)
		}
		addLinks(f, op.ConvertedTo)
		f.Status = "converted"
		changes = append(changes, "converted_to")
	}
	if op.Status != nil {
		f.Status = *op.Status
		changes = append(changes, "status")
	}
	if len(changes) == 0 {
		return invalid("nothing to update for %s", op.ID)
	}
	if err := checkFeedback(f); err != nil {
		return err
	}
	f.UpdatedAt = tx.Now
	tx.MarkFeedback()
	tx.Emit(model.EvFeedbackUpdated, map[string]any{"feedback_id": op.ID, "status": string(f.Status), "changes": changes})
	return nil
}
