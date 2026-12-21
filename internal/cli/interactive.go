package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/brief"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/launcher"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/project"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/registry"
)

// prompt prints question and reads one line. ok is false at end of input.
func (a *App) prompt(question string) (answer string, ok bool) {
	fmt.Fprint(a.Out, question)
	line, err := a.in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		fmt.Fprintln(a.Out)
		return "", false
	}
	return strings.TrimSpace(line), true
}

// confirm asks a [Y/n] question. Empty input means yes; end of input means no.
func (a *App) confirm(question string) bool {
	ans, ok := a.prompt(question)
	if !ok {
		return false
	}
	switch strings.ToLower(ans) {
	case "", "y", "yes":
		return true
	}
	return false
}

// interactive is `hopback` with no arguments.
// It runs the TUI in a terminal, and the plain prompts otherwise or with
// --plain.
func (a *App) interactive() error {
	inProject := true
	if _, err := project.Find(a.WorkDir); errors.Is(err, project.ErrNotProject) {
		inProject = false
	} else if err != nil {
		return err
	}
	if a.useTUI() {
		return a.runTUI(inProject)
	}
	if !inProject {
		return a.pickProject()
	}
	pc, err := a.openHuman("")
	if err != nil {
		return err
	}
	return a.projectMenu(pc)
}

func (a *App) pickProject() error {
	entries, err := registry.Load(a.Home)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(a.Out, "No projects yet. Run `hopback init` in a repo.")
		return nil
	}
	for i, e := range entries {
		headline := "(missing)"
		if !missing(e) {
			if s, err := a.summarize(e); err == nil {
				headline = s.Headline
			} else {
				headline = "(error: " + err.Error() + ")"
			}
		}
		fmt.Fprintf(a.Out, "  %d) %s  %s\n", i+1, e.Name, headline)
	}
	for {
		ans, ok := a.prompt("Project number (q to quit): ")
		if !ok || ans == "" || strings.EqualFold(ans, "q") {
			return nil
		}
		n, err := strconv.Atoi(ans)
		if err != nil || n < 1 || n > len(entries) {
			fmt.Fprintln(a.Out, "Not a project number.")
			continue
		}
		pc, err := a.openHuman(entries[n-1].ID)
		if err != nil {
			return err
		}
		return a.projectMenu(pc)
	}
}

type menuItem struct {
	label string
	kind  string // build, reopen or concierge
	run   func() (launcher.Outcome, error)
}

// menu is a project's brief and the session actions offered after it. The
// plain prompts and the TUI build it the same way.
type menu struct {
	in    brief.Input
	brief brief.Brief
	items []menuItem
	def   int // index of the default item
}

func (a *App) buildHarness(pc *projectCtx, t *model.Task) string {
	id := ""
	if t != nil {
		id = t.ID
	}
	return a.adapter(pc.Prefs.Resolve(id).Harness).DisplayName()
}

func (a *App) menuFor(pc *projectCtx) (menu, error) {
	in, err := a.briefInput(pc)
	if err != nil {
		return menu{}, err
	}
	b := brief.Build(in)
	obj := objective(in.Snapshot)
	build := menuItem{label: "Start building", kind: "build", run: func() (launcher.Outcome, error) { return a.fresh(pc, obj, false) }}
	if obj != nil {
		build.label = "Continue building: " + obj.ID + " " + obj.Title
	}
	if len(a.Others) > 0 {
		build.label += " (" + a.buildHarness(pc, obj) + ")"
	}
	items := []menuItem{build}
	if last, err := pc.Sessions.LatestBuild(); err != nil {
		return menu{}, err
	} else if last != nil && last.NativeSessionID != "" && a.original(last.Agent) != nil {
		reopen := a.launcherFor(pc)
		reopen.Adapter = a.original(last.Agent)
		prev := *last
		items = append(items, menuItem{
			label: fmt.Sprintf("Reopen last build conversation (%s, %s)", reopen.Adapter.DisplayName(), brief.Ago(a.Now(), prev.LastActivity())),
			kind:  "reopen",
			run:   func() (launcher.Outcome, error) { return reopen.Reopen(prev) },
		})
	}
	label := "Talk to the concierge"
	if len(a.Others) > 0 {
		label += " (" + a.adapter(pc.Prefs.Harness).DisplayName() + ")"
	}
	items = append(items, menuItem{label: label, kind: "concierge", run: func() (launcher.Outcome, error) { return a.fresh(pc, nil, true) }})
	def := len(items) - 1 // the concierge
	if b.Mode == "mid_feature" && !b.Empty {
		def = 0
	}
	return menu{in: in, brief: b, items: items, def: def}, nil
}

// projectMenu shows the brief, then offers the next session.
func (a *App) projectMenu(pc *projectCtx) error {
	mn, err := a.menuFor(pc)
	if err != nil {
		return err
	}
	brief.Render(a.Out, mn.brief)
	fmt.Fprintln(a.Out)
	items, def := mn.items, mn.def+1
	for i, it := range items {
		fmt.Fprintf(a.Out, "  %d) %s\n", i+1, it.label)
	}
	fmt.Fprintln(a.Out, "  q) Quit")
	for {
		ans, ok := a.prompt(fmt.Sprintf("Choose [%d]: ", def))
		if !ok || strings.EqualFold(ans, "q") {
			return nil
		}
		n := def
		if ans != "" {
			if n, err = strconv.Atoi(ans); err != nil || n < 1 || n > len(items) {
				fmt.Fprintln(a.Out, "Choose one of the numbers above, or q.")
				continue
			}
		}
		out, err := items[n-1].run()
		return a.afterSession(pc, out, err)
	}
}

// followUp is what Hopback offers once a session has ended. kind is
// "concierge" after a parked build, "build" after a concierge set a next
// task (task), or "" for nothing. notice is a short line for the TUI's
// status bar; warn marks it as something the developer should notice.
type followUp struct {
	kind   string
	task   *model.Task
	notice string
	warn   bool
}

func (a *App) followUp(pc *projectCtx, out launcher.Outcome) (followUp, error) {
	switch {
	case out.Session.Role == "build" && out.Parked:
		return followUp{kind: "concierge", notice: "Parked. Press enter to talk to the concierge about what's next."}, nil
	case out.Session.Role == "build" && out.Session.LastCheckpoint() != nil:
		cp := out.Session.LastCheckpoint()
		return followUp{warn: true, notice: fmt.Sprintf("Session ended without a handoff. Its last checkpoint (%s, saved %s) is kept for the next session. Type /park before closing to leave a full handoff.", cp.File, brief.Ago(a.Now(), cp.At))}, nil
	case out.Session.Role == "build":
		return followUp{warn: true, notice: "Session ended without a handoff. Next time, type /park before closing so the next session knows where you stopped."}, nil
	case out.NextSet != nil:
		snap, err := pc.Store.Load()
		if err != nil {
			return followUp{}, err
		}
		if t := findTask(snap.Backlog.Items, out.NextSet.TaskID); t != nil {
			return followUp{kind: "build", task: t, notice: fmt.Sprintf("The concierge picked %s %s. Press enter to start building it.", t.ID, t.Title)}, nil
		}
	}
	return followUp{}, nil
}

// afterSession is the plain post-session loop: a parked build offers the
// concierge; a concierge that set a next task offers to build it.
func (a *App) afterSession(pc *projectCtx, out launcher.Outcome, err error) error {
	for {
		if err != nil {
			return err
		}
		f, ferr := a.followUp(pc, out)
		if ferr != nil {
			return ferr
		}
		switch f.kind {
		case "concierge":
			if !a.confirm("Parked. Talk to the concierge about what's next? [Y/n] ") {
				return nil
			}
			out, err = a.fresh(pc, nil, true)
		case "build":
			if !a.confirm(fmt.Sprintf("Start building %s %s? [Y/n] ", f.task.ID, f.task.Title)) {
				return nil
			}
			out, err = a.fresh(pc, f.task, false)
		default:
			if f.notice != "" {
				fmt.Fprintln(a.Out, f.notice)
			}
			return nil
		}
	}
}
