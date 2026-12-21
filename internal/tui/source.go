// Package tui is the interactive terminal UI behind `hopback` with no
// arguments. It shows what the project files hold and writes only through
// store operations handed to its Source; it holds no project logic of its own
// and knows nothing about any particular agent.
package tui

import (
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
)

// ProjectRow is one line of the project picker.
type ProjectRow struct {
	Key        string // passed back to Source.Load
	Name       string
	Status     string
	LastWorked string
	Headline   string
	Open       int
	Review     int
	Missing    bool   // the project's files are gone
	Err        string // the project could not be summarised
}

// ProjectView is everything the project screen shows.
type ProjectView struct {
	Prefs    agent.Preferences
	Agent    string
	ID       string // the project ID, matched against ProjectRow.Key
	Name     string
	Brief    string // the rendered status brief, plain text
	Snapshot store.Snapshot
	Actions  []Action // session actions, in menu order
	Default  int      // index of the default action
}

// Action is one session the developer can start from the project screen.
type Action struct {
	Label string
	Kind  string // "build", "reopen" or "concierge"; picks the icon
}

// Options adjusts how the TUI looks.
type Options struct {
	Icons  IconSet // zero value: Nerd Font icons
	Return *Return // reopen a project after a session; nil opens as usual
}

// Return reopens a project's screen when the TUI comes back after a session
// ended. The Source's view decides which action is preselected (its Default).
type Return struct {
	Key    string // the project, as passed to Source.Load
	Notice string // shown in the status line; may be empty
	Warn   bool   // show Notice as a warning
}

// Source is what the TUI reads from and writes through. The CLI implements
// it with the same core functions its commands use.
type Source interface {
	Projects() ([]ProjectRow, error)
	Load(key string) (ProjectView, error)
	// Apply runs store operations on the project as one transaction,
	// attributed to the human at the keyboard.
	Apply(key string, ops ...store.Op) error
}

// Result is what the developer chose. Action is an index into the last
// loaded ProjectView.Actions for ProjectKey, or -1 to quit.
type Result struct {
	ProjectKey string
	Action     int
}
