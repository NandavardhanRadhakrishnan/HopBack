package session

import (
	"fmt"
	"strings"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/fsutil"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
)

// CheckpointError lists everything that stopped a checkpoint.
type CheckpointError struct{ Missing []string }

func (e *CheckpointError) Error() string {
	return "checkpoint not saved:\n  - " + strings.Join(e.Missing, "\n  - ")
}

// Checkpoint saves a handoff-shaped snapshot of an active build session
// without ending it. Every checkpoint is kept, as
// sessions/<id>.checkpoint-<n>.md. The session's status does not change.
// On any failure nothing is written.
func (m *Manager) Checkpoint(sessionID string, handoff []byte) (model.Checkpoint, error) {
	var cp model.Checkpoint
	err := m.Store.WithLock(func() error {
		s, err := m.Get(sessionID)
		if err != nil {
			return err
		}
		if s.Role != "build" {
			return &store.ValidationError{Msg: "only build sessions checkpoint"}
		}
		if s.Status != "active" {
			hint := ""
			if s.Status == "parked" {
				hint = "; run `hopback session park` again to update its handoff"
			}
			return &store.ValidationError{Msg: "session " + sessionID + " is " + string(s.Status) + " and can't checkpoint" + hint}
		}
		if missing := missingSections(handoff); len(missing) > 0 {
			return &CheckpointError{Missing: missing}
		}
		cp = model.Checkpoint{
			At:   m.Store.Now().UTC(),
			File: fmt.Sprintf("sessions/%s.checkpoint-%d.md", sessionID, len(s.Checkpoints)+1),
		}
		if err := fsutil.WriteFileAtomic(m.Store.Path(cp.File), handoff, 0o644); err != nil {
			return err
		}
		s.Checkpoints = append(s.Checkpoints, cp)
		if err := fsutil.WriteJSON(m.path(s.ID), s); err != nil {
			return err
		}
		ev := m.Store.NewEvent(model.EvSessionCheckpointed, model.Attribution{Session: s.ID, Agent: s.Agent}, map[string]any{"checkpoint": cp.File})
		return m.Store.AppendEventsLocked(ev)
	})
	return cp, err
}

// LatestCheckpoint finds the newest resume point among build sessions other
// than exclude (a park's handoff, or the last checkpoint of a session that
// has not parked). It returns that session and checkpoint only when the
// newest resume point is a checkpoint, i.e. newer than every park. Otherwise
// it returns nil: the latest park's handoff is the resume point.
func LatestCheckpoint(sessions []model.Session, exclude string) (*model.Session, *model.Checkpoint) {
	var best *model.Session
	var bestCP *model.Checkpoint
	var bestAt int64
	for i := range sessions {
		s := &sessions[i]
		if s.Role != "build" || s.ID == exclude {
			continue
		}
		var at int64
		var cp *model.Checkpoint
		switch {
		case s.Status == "parked" && s.ParkedAt != nil:
			at = s.ParkedAt.UnixNano()
		case s.LastCheckpoint() != nil:
			cp = s.LastCheckpoint()
			at = cp.At.UnixNano()
		default:
			continue
		}
		if best == nil || at > bestAt {
			best, bestCP, bestAt = s, cp, at
		}
	}
	if bestCP == nil {
		return nil, nil
	}
	return best, bestCP
}
