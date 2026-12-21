package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
)

type screen int

const (
	scrPicker screen = iota
	scrProject
)

type tab int

const (
	tabBrief tab = iota
	tabBacklog
	tabDecisions
	tabFeedback
	numTabs
)

var tabNames = [numTabs]string{"Brief", "Backlog", "Decisions", "Feedback"}

// choice is the status or priority picker shown over the backlog.
type choice struct {
	field   string // "status" or "priority"
	taskID  string
	options []string
	cur     int
}

// Model is the Bubble Tea model. Every write goes through Source.Apply.
type Model struct {
	src           Source
	icons         IconSet
	width, height int
	screen        screen

	// picker
	rows      []ProjectRow
	pickCur   int
	filter    string
	filtering bool

	// project
	key        string
	view       ProjectView
	tab        tab
	briefOff   int
	actCur     int
	showAll    [numTabs]bool
	cur, off   [numTabs]int
	detail     bool
	detailOff  int
	grab       []string // task IDs in their new order while a task is grabbed
	grabID     string
	choice     *choice
	switcher   *agentSwitcher
	catalogs   map[string]agent.Catalog
	generation int

	status    string
	statusErr bool
	moving    bool // the status line describes a move in progress
	result    Result
}

// New builds the model. opts.Return opens that project with its notice;
// otherwise inProject opens the project in the working directory (key "")
// and the picker is shown first when it is false.
func New(src Source, inProject bool, opts Options) (*Model, error) {
	m := &Model{src: src, icons: ParseIcons(string(opts.Icons)), width: 80, height: 24, result: Result{Action: -1}}
	if r := opts.Return; r != nil {
		v, err := src.Load(r.Key)
		if err != nil {
			return nil, err
		}
		m.enterProject(r.Key, v)
		m.status, m.statusErr = r.Notice, r.Warn && r.Notice != ""
		return m, nil
	}
	if inProject {
		v, err := src.Load("")
		if err != nil {
			return nil, err
		}
		m.enterProject("", v)
		return m, nil
	}
	rows, err := src.Projects()
	if err != nil {
		return nil, err
	}
	m.rows = rows
	return m, nil
}

// Run shows the TUI until the developer quits or picks a session action.
func Run(src Source, inProject bool, opts Options, progOpts ...tea.ProgramOption) (Result, error) {
	m, err := New(src, inProject, opts)
	if err != nil {
		return Result{Action: -1}, err
	}
	final, err := tea.NewProgram(m, append([]tea.ProgramOption{tea.WithAltScreen()}, progOpts...)...).Run()
	if err != nil {
		return Result{Action: -1}, err
	}
	return final.(*Model).result, nil
}

// Result is what the developer chose; Action is -1 until they pick one.
func (m *Model) Result() Result { return m.result }

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) setStatus(msg string)       { m.status, m.statusErr, m.moving = msg, false, false }
func (m *Model) setError(err error)         { m.status, m.statusErr, m.moving = err.Error(), true, false }
func (m *Model) clearStatus()               { m.status, m.statusErr, m.moving = "", false, false }
func (m *Model) quit() (tea.Model, tea.Cmd) { return m, tea.Quit }

func (m *Model) enterProject(key string, v ProjectView) {
	m.screen, m.key, m.view = scrProject, key, v
	m.tab, m.briefOff, m.actCur = tabBrief, 0, v.Default
	m.cur, m.off, m.showAll = [numTabs]int{}, [numTabs]int{}, [numTabs]bool{}
	m.detail, m.grab, m.grabID, m.choice = false, nil, "", nil
	m.clearStatus()
}

// reload rereads the project after a write or on request, keeping the
// cursor positions where they still fit.
func (m *Model) reload() {
	v, err := m.src.Load(m.key)
	if err != nil {
		m.setError(err)
		return
	}
	m.view = v
	if m.actCur >= len(v.Actions) {
		m.actCur = v.Default
	}
	for t := tabBacklog; t < numTabs; t++ {
		m.clampCursor(t)
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case catalogMsg:
		if msg.generation == m.generation {
			m.catalogs[msg.harness] = msg.models
			if sw := m.switcher; sw != nil && sw.id == msg.id && sw.pending && sw.draft.Resolve(sw.task).Harness == msg.harness {
				m.switchAgent("enter")
			}
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		if m.switcher != nil {
			m.switchAgent(msg.String())
			return m, nil
		}
		if (msg.String() == "h" || msg.String() == "H") && !(m.screen == scrPicker && m.filtering) {
			return m, m.openAgents()
		}
		if m.screen == scrPicker {
			return m.updatePicker(msg)
		}
		before := m.tab
		result, cmd := m.updateProject(msg)
		if m.screen == scrProject && m.tab == tabBacklog && (before != m.tab || msg.String() == "ctrl+r") {
			return result, m.discoverBacklog()
		}
		return result, cmd
	}
	return m, nil
}

// ---- picker ----

func (m *Model) visibleRows() []ProjectRow {
	if m.filter == "" {
		return m.rows
	}
	var out []ProjectRow
	f := strings.ToLower(m.filter)
	for _, r := range m.rows {
		if strings.Contains(strings.ToLower(r.Name), f) {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) updatePicker(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := m.visibleRows()
	key := k.String()
	if m.filtering {
		switch {
		case key == "enter":
			m.filtering = false
			return m, nil
		case key == "esc":
			m.filtering, m.filter, m.pickCur = false, "", 0
			return m, nil
		case key == "backspace":
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
			}
			m.pickCur = 0
			return m, nil
		case k.Type == tea.KeyRunes || k.Type == tea.KeySpace:
			m.filter += string(k.Runes)
			if k.Type == tea.KeySpace {
				m.filter += " "
			}
			m.pickCur = 0
			return m, nil
		}
	}
	switch key {
	case "q":
		return m.quit()
	case "esc":
		if m.filter != "" {
			m.filter, m.pickCur = "", 0
			return m, nil
		}
		return m.quit()
	case "/":
		m.filtering = true
	case "up", "k":
		if m.pickCur > 0 {
			m.pickCur--
		}
	case "down", "j":
		if m.pickCur < len(rows)-1 {
			m.pickCur++
		}
	case "ctrl+r":
		if r, err := m.src.Projects(); err != nil {
			m.setError(err)
		} else {
			m.rows = r
			m.pickCur = min(m.pickCur, max(len(m.visibleRows())-1, 0))
		}
	case "enter":
		if len(rows) == 0 {
			return m, nil
		}
		r := rows[m.pickCur]
		if r.Missing {
			m.setStatus(r.Name + ": the project's files are missing")
			return m, nil
		}
		v, err := m.src.Load(r.Key)
		if err != nil {
			m.setError(err)
			return m, nil
		}
		m.enterProject(r.Key, v)
	}
	return m, nil
}

// ---- project ----

func (m *Model) backToPicker() (tea.Model, tea.Cmd) {
	rows, err := m.src.Projects()
	if err != nil {
		m.setError(err)
		return m, nil
	}
	m.screen, m.rows, m.filter, m.filtering = scrPicker, rows, "", false
	m.pickCur = 0
	for i, r := range rows {
		if r.Key == m.key || r.Key == m.view.ID {
			m.pickCur = i
		}
	}
	m.clearStatus()
	return m, nil
}

func (m *Model) updateProject(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if m.choice != nil {
		return m.updateChoice(key)
	}
	if m.grab != nil {
		return m.updateGrab(key)
	}
	if m.detail {
		switch key {
		case "esc", "enter", "backspace":
			m.detail = false
		case "q":
			return m.quit()
		case "up", "k":
			m.detailOff = max(m.detailOff-1, 0)
		case "down", "j":
			m.detailOff++
		case "pgup":
			m.detailOff = max(m.detailOff-m.bodyHeight(), 0)
		case "pgdown", " ":
			m.detailOff += m.bodyHeight()
		}
		return m, nil
	}
	switch key {
	case "q":
		return m.quit()
	case "esc":
		return m.backToPicker()
	case "tab":
		m.tab = (m.tab + 1) % numTabs
		m.clearStatus()
		return m, nil
	case "shift+tab":
		m.tab = (m.tab + numTabs - 1) % numTabs
		m.clearStatus()
		return m, nil
	case "1", "2", "3", "4":
		m.tab = tab(key[0] - '1')
		m.clearStatus()
		return m, nil
	case "ctrl+r":
		m.reload()
		if !m.statusErr {
			m.setStatus("Reloaded.")
		}
		return m, nil
	}
	if m.tab == tabBrief {
		return m.updateBrief(key)
	}
	return m.updateList(key)
}

func (m *Model) updateBrief(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up":
		if m.actCur > 0 {
			m.actCur--
		}
	case "down":
		if m.actCur < len(m.view.Actions)-1 {
			m.actCur++
		}
	case "k":
		m.briefOff = max(m.briefOff-1, 0)
	case "j":
		m.briefOff++
	case "pgup":
		m.briefOff = max(m.briefOff-m.briefHeight(), 0)
	case "pgdown", " ":
		m.briefOff += m.briefHeight()
	case "home", "g":
		m.briefOff = 0
	case "enter":
		if len(m.view.Actions) == 0 {
			return m, nil
		}
		m.result = Result{ProjectKey: m.key, Action: m.actCur}
		return m.quit()
	}
	return m, nil
}

// listLen is the number of rows the list on tab t shows.
func (m *Model) listLen(t tab) int {
	switch t {
	case tabBacklog:
		return len(m.tasks())
	case tabDecisions:
		return len(m.decisions())
	case tabFeedback:
		return len(m.feedback())
	}
	return 0
}

func (m *Model) clampCursor(t tab) {
	n := m.listLen(t)
	if m.cur[t] >= n {
		m.cur[t] = max(n-1, 0)
	}
}

func (m *Model) updateList(key string) (tea.Model, tea.Cmd) {
	t := m.tab
	n := m.listLen(t)
	switch key {
	case "up", "k":
		if m.cur[t] > 0 {
			m.cur[t]--
		}
	case "down", "j":
		if m.cur[t] < n-1 {
			m.cur[t]++
		}
	case "pgup":
		m.cur[t] = max(m.cur[t]-m.bodyHeight(), 0)
	case "pgdown":
		m.cur[t] = max(min(m.cur[t]+m.bodyHeight(), n-1), 0)
	case "home", "g":
		m.cur[t] = 0
	case "end", "G":
		m.cur[t] = max(n-1, 0)
	case "a":
		m.showAll[t] = !m.showAll[t]
		m.clampCursor(t)
	case "enter":
		if n > 0 {
			m.detail, m.detailOff = true, 0
		}
	}
	if t == tabBacklog && n > 0 {
		task := m.tasks()[m.cur[t]]
		switch key {
		case "s":
			m.openChoice("status", task.ID, string(task.Status), model.TaskStatusValues())
		case "p":
			m.openChoice("priority", task.ID, string(task.Priority), model.PriorityValues())
		case " ":
			m.grabID = task.ID
			for _, x := range m.tasks() {
				m.grab = append(m.grab, x.ID)
			}
			m.setStatus("Moving " + task.ID + ". Drop it where it belongs.")
			m.moving = true
		}
	}
	return m, nil
}

func (m *Model) openChoice(field, taskID, current string, options []string) {
	m.choice = &choice{field: field, taskID: taskID, options: options}
	if i := slices.Index(options, current); i >= 0 {
		m.choice.cur = i
	}
	m.clearStatus()
}

func (m *Model) updateChoice(key string) (tea.Model, tea.Cmd) {
	c := m.choice
	switch key {
	case "esc", "q":
		m.choice = nil
	case "up", "k":
		if c.cur > 0 {
			c.cur--
		}
	case "down", "j":
		if c.cur < len(c.options)-1 {
			c.cur++
		}
	case "enter":
		m.choice = nil
		val := c.options[c.cur]
		op := store.TaskUpdate{ID: c.taskID}
		cur := m.taskByID(c.taskID)
		if c.field == "status" {
			if cur != nil && string(cur.Status) == val {
				return m, nil
			}
			s := model.TaskStatus(val)
			op.Status = &s
		} else {
			if cur != nil && string(cur.Priority) == val {
				return m, nil
			}
			p := model.Priority(val)
			op.Priority = &p
		}
		if err := m.src.Apply(m.key, op); err != nil {
			m.setError(err)
			return m, nil
		}
		m.reload()
		if !m.statusErr {
			m.setStatus(fmt.Sprintf("%s %s set to %s.", c.taskID, c.field, val))
		}
	}
	return m, nil
}

func (m *Model) updateGrab(key string) (tea.Model, tea.Cmd) {
	i := slices.Index(m.grab, m.grabID)
	switch key {
	case "up", "k":
		if i > 0 {
			m.grab[i-1], m.grab[i] = m.grab[i], m.grab[i-1]
			m.cur[tabBacklog] = i - 1
		}
	case "down", "j":
		if i < len(m.grab)-1 {
			m.grab[i+1], m.grab[i] = m.grab[i], m.grab[i+1]
			m.cur[tabBacklog] = i + 1
		}
	case "esc":
		m.cancelGrab()
		m.setStatus("Move cancelled.")
	case "enter", " ":
		m.drop()
	case "q":
		m.cancelGrab()
		return m.quit()
	}
	return m, nil
}

func (m *Model) cancelGrab() {
	if i := slices.Index(m.orderedIDs(), m.grabID); i >= 0 {
		m.cur[tabBacklog] = i
	}
	m.grab, m.grabID = nil, ""
	m.clampCursor(tabBacklog)
}

// drop saves the grabbed task's new place as one reorder of the whole
// backlog. Hidden (closed) tasks keep their places; the grabbed task lands
// just before the visible task that now follows it.
func (m *Model) drop() {
	id, order := m.grabID, m.grab
	visible := m.orderedIDs()
	m.grab, m.grabID = nil, ""
	if slices.Equal(order, visible) {
		m.clampCursor(tabBacklog)
		m.setStatus("Not moved.")
		return
	}
	i := slices.Index(order, id)
	all := slices.DeleteFunc(m.allIDs(), func(x string) bool { return x == id })
	at := len(all)
	if i+1 < len(order) {
		at = slices.Index(all, order[i+1])
	} else if i > 0 {
		at = slices.Index(all, order[i-1]) + 1
	}
	all = slices.Insert(all, at, id)
	if err := m.src.Apply(m.key, store.TaskReorder{IDs: all}); err != nil {
		m.setError(err)
		m.cancelGrab()
		return
	}
	m.reload()
	if j := slices.Index(m.orderedIDs(), id); j >= 0 {
		m.cur[tabBacklog] = j
	}
	if !m.statusErr {
		m.setStatus("Moved " + id + ".")
	}
}

// ---- data ----

func (m *Model) byRank() []model.Task {
	items := slices.Clone(m.view.Snapshot.Backlog.Items)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Rank < items[j].Rank })
	return items
}

func (m *Model) allIDs() []string {
	var ids []string
	for _, t := range m.byRank() {
		ids = append(ids, t.ID)
	}
	return ids
}

// orderedIDs is the backlog list as it stands on disk, without a grab.
func (m *Model) orderedIDs() []string {
	var ids []string
	for _, t := range m.byRank() {
		if m.showAll[tabBacklog] || t.IsOpen() {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// tasks is the backlog list as shown, in the grabbed order while moving.
func (m *Model) tasks() []model.Task {
	if m.grab != nil {
		out := make([]model.Task, 0, len(m.grab))
		for _, id := range m.grab {
			if t := m.taskByID(id); t != nil {
				out = append(out, *t)
			}
		}
		return out
	}
	var out []model.Task
	for _, t := range m.byRank() {
		if m.showAll[tabBacklog] || t.IsOpen() {
			out = append(out, t)
		}
	}
	return out
}

func (m *Model) taskByID(id string) *model.Task {
	items := m.view.Snapshot.Backlog.Items
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

// decisions lists open decisions, then (with all shown) the rest.
func (m *Model) decisions() []model.Decision {
	var open, rest []model.Decision
	for _, d := range m.view.Snapshot.Decisions.Items {
		if d.Status == "open" {
			open = append(open, d)
		} else if m.showAll[tabDecisions] {
			rest = append(rest, d)
		}
	}
	return append(open, rest...)
}

// feedback lists open feedback, then (with all shown) the rest.
func (m *Model) feedback() []model.Feedback {
	var open, rest []model.Feedback
	for _, f := range m.view.Snapshot.Feedback.Items {
		if f.IsOpen() {
			open = append(open, f)
		} else if m.showAll[tabFeedback] {
			rest = append(rest, f)
		}
	}
	return append(open, rest...)
}
