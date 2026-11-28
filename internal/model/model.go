// Package model holds Hopback's data types. Every type here is serialised to
// a documented JSON file in .hopback/ with snake_case field names.
package model

import "time"

const SchemaVersion = 1

// HumanAgent attributes a write the developer made directly (from the TUI)
// outside any agent session.
const HumanAgent = "human"

// Attribution names the session and agent behind a write.
type Attribution struct {
	Session string `json:"session"`
	Agent   string `json:"agent"`
}

type Project struct {
	SchemaVersion int       `json:"schema_version"`
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description,omitempty"`
	Stack         []string  `json:"stack,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Review marks a task flagged for the developer to review, and why.
type Review struct {
	Reason  string `json:"reason"`
	EventID string `json:"event_id"`
}

type Task struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Description   string     `json:"description,omitempty"`
	Type          TaskType   `json:"type"`
	Priority      Priority   `json:"priority"`
	Status        TaskStatus `json:"status"`
	Rank          int        `json:"rank"`
	DependsOn     []string   `json:"depends_on,omitempty"`
	NeedsReview   *Review    `json:"needs_review,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	SourceSession string     `json:"source_session,omitempty"`
	RecordedBy    string     `json:"recorded_by,omitempty"`
	Origin        Origin     `json:"origin"`
}

// IsOpen reports whether the task still counts as work left.
func (t Task) IsOpen() bool { return t.Status != "completed" && t.Status != "cancelled" }

type Backlog struct {
	SchemaVersion int    `json:"schema_version"`
	Items         []Task `json:"items"`
}

type Option struct {
	Name      string `json:"name"`
	Tradeoffs string `json:"tradeoffs,omitempty"`
}

type Decision struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Status        DecisionStatus `json:"status"`
	Context       string         `json:"context,omitempty"`
	Options       []Option       `json:"options,omitempty"`
	Decision      string         `json:"decision,omitempty"`
	Rationale     string         `json:"rationale,omitempty"`
	Supersedes    string         `json:"supersedes,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	DecidedAt     *time.Time     `json:"decided_at,omitempty"`
	SourceSession string         `json:"source_session,omitempty"`
	RecordedBy    string         `json:"recorded_by,omitempty"`
}

type Decisions struct {
	SchemaVersion int        `json:"schema_version"`
	Items         []Decision `json:"items"`
}

type CurrentFeature struct {
	TaskID    string `json:"task_id"`
	Why       string `json:"why"`
	StoppedAt string `json:"stopped_at"`
	NextStep  string `json:"next_step"`
}

// Pick is a recommended task, or an alternative, with the reason for it.
// The recommended next is always a task. An alternative names exactly one of
// a task (TaskID) or a decision to settle (DecisionID).
type Pick struct {
	TaskID     string `json:"task_id,omitempty"`
	DecisionID string `json:"decision_id,omitempty"`
	Reason     string `json:"reason"`
}

// Ref is the ID the pick names: its task, or else its decision.
func (p Pick) Ref() string {
	if p.TaskID != "" {
		return p.TaskID
	}
	return p.DecisionID
}

// State is the latest agent-written project status, the brief's source.
type State struct {
	SchemaVersion   int             `json:"schema_version"`
	Revision        int             `json:"revision"`
	UpdatedAt       *time.Time      `json:"updated_at,omitempty"`
	UpdatedBy       *Attribution    `json:"updated_by,omitempty"`
	ProjectStatus   ProjectStatus   `json:"project_status"`
	Mode            Mode            `json:"mode,omitempty"`
	BottomLine      string          `json:"bottom_line,omitempty"`
	CurrentFeature  *CurrentFeature `json:"current_feature,omitempty"`
	Blockers        []string        `json:"blockers,omitempty"`
	RecommendedNext *Pick           `json:"recommended_next,omitempty"`
	Alternatives    []Pick          `json:"alternatives,omitempty"`
}

type Session struct {
	SchemaVersion   int           `json:"schema_version"`
	ID              string        `json:"id"`
	ProjectID       string        `json:"project_id"`
	Role            Role          `json:"role"`
	Agent           string        `json:"agent"`
	NativeSessionID string        `json:"native_session_id,omitempty"`
	Name            string        `json:"name,omitempty"`
	ObjectiveTaskID string        `json:"objective_task_id,omitempty"`
	Status          SessionStatus `json:"status"`
	Launched        bool          `json:"launched"`
	ResumedFrom     string        `json:"resumed_from,omitempty"`
	StartedAt       time.Time     `json:"started_at"`
	EndedAt         *time.Time    `json:"ended_at,omitempty"`
	ParkedAt        *time.Time    `json:"parked_at,omitempty"`
	Handoff         string        `json:"handoff,omitempty"`
	Checkpoints     []Checkpoint  `json:"checkpoints,omitempty"`
}

// Checkpoint is a handoff-shaped snapshot saved mid-session. It never parks
// the session; it is the resume point if the session ends without a park.
type Checkpoint struct {
	At   time.Time `json:"at"`
	File string    `json:"file"`
}

// LastCheckpoint is the session's most recent checkpoint, or nil.
func (s Session) LastCheckpoint() *Checkpoint {
	if len(s.Checkpoints) == 0 {
		return nil
	}
	return &s.Checkpoints[len(s.Checkpoints)-1]
}

// LastActivity is the latest of the session's start, park, end and last
// checkpoint times.
func (s Session) LastActivity() time.Time {
	t := s.StartedAt
	var cp *time.Time
	if c := s.LastCheckpoint(); c != nil {
		cp = &c.At
	}
	for _, p := range []*time.Time{s.ParkedAt, s.EndedAt, cp} {
		if p != nil && p.After(t) {
			t = *p
		}
	}
	return t
}

// Event is one line of the append-only events.jsonl.
type Event struct {
	ID      string         `json:"id"`
	TS      time.Time      `json:"ts"`
	Type    string         `json:"type"`
	Session string         `json:"session,omitempty"`
	Agent   string         `json:"agent"`
	Data    map[string]any `json:"data,omitempty"`
}

// Feedback is something the developer said about the project: a bug they
// hit, a request, or a question. Text holds their words verbatim. A feedback
// item is open while it is raised; it closes when it is answered, accepted,
// converted into tasks or decisions (ConvertedTo), or dismissed.
type Feedback struct {
	ID            string         `json:"id"`
	Type          FeedbackType   `json:"type"`
	Text          string         `json:"text"`
	About         []string       `json:"about,omitempty"`
	Status        FeedbackStatus `json:"status"`
	Answer        string         `json:"answer,omitempty"`
	Note          string         `json:"note,omitempty"`
	ConvertedTo   []string       `json:"converted_to,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	SourceSession string         `json:"source_session,omitempty"`
	RecordedBy    string         `json:"recorded_by,omitempty"`
}

// IsOpen reports whether the feedback still waits to be acted on.
func (f Feedback) IsOpen() bool { return f.Status == "raised" }

type FeedbackList struct {
	SchemaVersion int        `json:"schema_version"`
	Items         []Feedback `json:"items"`
}
