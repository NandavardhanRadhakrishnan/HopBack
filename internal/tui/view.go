package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/brief"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

// bodyHeight is the number of lines between the header and the status line.
func (m *Model) footerHeight() int {
	if m.switcher != nil {
		return 6
	}
	return 2
}
func (m *Model) bodyHeight() int { return max(m.height-3-m.footerHeight(), 3) }

// briefHeight leaves room under the brief for the rule and the action menu.
func (m *Model) briefHeight() int { return max(m.bodyHeight()-1-len(m.view.Actions), 2) }

func runeLen(s string) int { return len([]rune(s)) }

// cut shortens plain text s to w runes.
func cut(s string, w int) string {
	r := []rune(s)
	if w <= 0 || len(r) <= w {
		return s
	}
	if w <= 1 {
		return string(r[:w])
	}
	return string(r[:w-1]) + "…"
}

// fit truncates or pads a styled string to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}

// clip truncates a styled line to w cells.
func clip(s string, w int) string {
	if ansi.StringWidth(s) > w {
		return ansi.Truncate(s, w, "…")
	}
	return s
}

// wrap word-wraps text to width w. Lines that fit are kept as they are.
// A wrapped line continues under its value column ("Label:  value") or,
// failing that, under its leading indent.
func wrap(text string, w int) []string {
	w = max(w, 10)
	var out []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		line = strings.TrimRight(line, "\r ")
		if runeLen(line) <= w {
			out = append(out, line)
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent > w/2 {
			indent = 0
			line = strings.TrimLeft(line, " ")
		}
		head, rest := line[:indent], line[indent:]
		if i := strings.Index(rest, "  "); i > 0 {
			j := i + len(rest[i:]) - len(strings.TrimLeft(rest[i:], " "))
			if runeLen(line[:indent+j]) < w/2 {
				head, rest = line[:indent+j], rest[j:]
			}
		}
		hang := strings.Repeat(" ", runeLen(head))
		cur, start := head, runeLen(head)
		for _, word := range strings.Fields(rest) {
			if runeLen(cur) > start && runeLen(cur)+1+runeLen(word) > w {
				out = append(out, cur)
				cur = hang
			}
			if runeLen(cur) > start {
				cur += " "
			}
			cur += word
		}
		out = append(out, cut(cur, w))
	}
	return out
}

// window returns at most h lines of lines starting at *off, clamping *off.
func window(lines []string, off *int, h int) []string {
	*off = min(*off, max(len(lines)-h, 0))
	*off = max(*off, 0)
	end := min(*off+h, len(lines))
	return lines[*off:end]
}

// follow keeps cursor cur visible in a list of height h scrolled to *off.
func follow(off *int, cur, h int) {
	if cur < *off {
		*off = cur
	}
	if cur >= *off+h {
		*off = cur - h + 1
	}
}

func pad(lines []string, h int) []string {
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines
}

func (m *Model) rule() string { return stLine.Render(strings.Repeat("─", max(m.width, 1))) }

func (m *Model) View() string {
	var lines []string
	if m.screen == scrPicker {
		lines = m.viewPicker()
	} else {
		lines = m.viewProject()
	}
	for i := range lines {
		lines[i] = clip(lines[i], m.width)
	}
	return strings.Join(lines, "\n")
}

// ---- footer ----

type hint struct{ key, does string }

func (m *Model) footer(status string, isErr bool, hints []hint) []string {
	if m.switcher != nil {
		return m.viewAgents()
	}
	var st string
	switch {
	case status != "" && isErr:
		st = stErr.Render(gError.in(m.icons) + " " + status)
	case status != "" && m.moving && m.grab != nil:
		st = stGrab.Render(gGrab.in(m.icons)) + " " + status
	case status != "":
		st = stAccent.Render(gOK.in(m.icons)) + " " + status
	}
	var parts []string
	if _, ok := m.src.(AgentSource); ok && m.switcher == nil && !(m.screen == scrPicker && m.filtering) {
		label := "harness"
		if m.screen != scrPicker && m.view.Agent != "" {
			label += " " + m.view.Agent
		}
		hints = append([]hint{{"h", label}}, hints...)
	}
	for _, h := range hints {
		parts = append(parts, stAccent.Render(h.key)+" "+stMuted.Render(h.does))
	}
	return []string{" " + st, " " + strings.Join(parts, "  ")}
}

// ---- picker ----

func (m *Model) viewPicker() []string {
	var lines []string
	big := m.height-m.footerHeight() >= 14 && m.width >= wordmarkWidth+2
	if big {
		lines = append(lines, "")
		for _, l := range renderWordmark() {
			lines = append(lines, "  "+l)
		}
		lines = append(lines, "  "+stMuted.Render("pick up where you left off"), "")
	} else {
		lines = append(lines, m.headerBar("projects", ""), "")
	}
	h := max(m.height-len(lines)-m.footerHeight(), 3)
	rows := m.visibleRows()
	switch {
	case len(m.rows) == 0:
		lines = append(lines, "  No projects yet. Run "+stAccent.Render("hopback init")+" in a repo to add one.")
	case len(rows) == 0:
		lines = append(lines, "  No project matches "+stBold.Render(m.filter)+". Press esc to clear the filter.")
	default:
		cols := []col{
			{title: "Project", width: 18},
			{title: "Status", width: 10},
			{title: "Open", width: 5, right: true},
			{title: "Review", width: 7, right: true, drop: 2, hideEmpty: true},
			{title: "Last worked", width: 12, drop: 3},
			{title: "Bottom line", flex: true, min: 16, drop: 1},
		}
		var cells [][]string
		for _, r := range rows {
			name := stBold.Render(gProject.in(m.icons) + " " + r.Name)
			switch {
			case r.Missing:
				cells = append(cells, []string{stMuted.Render(gMissing.in(m.icons) + " " + r.Name), stMuted.Render("missing"), "", "", "", stMuted.Render("The project's folder is gone.")})
				continue
			case r.Err != "":
				cells = append(cells, []string{name, stErr.Render("error"), "", "", "", stErr.Render(r.Err)})
				continue
			}
			review := ""
			if r.Review > 0 {
				review = stReview.Render(fmt.Sprintf("%s %d", gReview.in(m.icons), r.Review))
			}
			cells = append(cells, []string{name, m.statusLabel(orDash(r.Status)), fmt.Sprint(r.Open), review,
				stMuted.Render(r.LastWorked), stMuted.Render(r.Headline)})
		}
		lines = append(lines, m.table(cols, cells, m.pickCur, false, &m.off[0], h)...)
	}
	lines = pad(lines, m.height-m.footerHeight())
	status, isErr := m.status, m.statusErr
	hints := []hint{{"↑↓", "select"}, {"enter", "open"}, {"/", "filter"}, {"ctrl+r", "reload"}, {"q", "quit"}}
	if m.filtering {
		status, isErr = "Filter: "+m.filter+"▏", false
		hints = []hint{{"type", "to filter"}, {"enter", "done"}, {"esc", "clear"}}
	} else if m.filter != "" && status == "" {
		status = "Filter: " + m.filter
	}
	return append(lines, m.footer(status, isErr, hints)...)
}

// ---- table ----

// col is a table column. A flex column takes the space left; columns with
// a drop rank are hidden, highest rank first, when the flex column would
// be narrower than its min.
type col struct {
	title string
	width int
	flex  bool
	min   int
	right bool
	drop  int
	// hideEmpty hides the column when no row has anything in it.
	hideEmpty bool
}

// table renders a header, a rule and the visible rows of a scrolling table.
// Cells may be styled. cur is the selected row; grabbed marks it as moving.
func (m *Model) table(cols []col, rows [][]string, cur int, grabbed bool, off *int, h int) []string {
	const gutter, gap = 2, 2
	visible := make([]bool, len(cols))
	for i, c := range cols {
		visible[i] = true
		if c.hideEmpty {
			visible[i] = false
			for _, r := range rows {
				if i < len(r) && r[i] != "" {
					visible[i] = true
					break
				}
			}
		}
	}
	flexW := func() int {
		used, n := gutter, 0
		for i, c := range cols {
			if visible[i] {
				n++
				if !c.flex {
					used += c.width
				}
			}
		}
		used += gap * max(n-1, 0)
		return m.width - used - 1
	}
	for flexW() < flexMin(cols) {
		worst := -1
		for i, c := range cols {
			if visible[i] && c.drop > 0 && (worst < 0 || c.drop > cols[worst].drop) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		visible[worst] = false
	}
	fw := max(flexW(), 4)
	width := func(c col) int {
		if c.flex {
			return fw
		}
		return c.width
	}
	line := func(cells []string) string {
		var parts []string
		for i, c := range cols {
			if !visible[i] {
				continue
			}
			s := ""
			if i < len(cells) {
				s = cells[i]
			}
			if c.right {
				s = strings.Repeat(" ", max(width(c)-ansi.StringWidth(s), 0)) + s
			}
			parts = append(parts, fit(s, width(c)))
		}
		return strings.Join(parts, strings.Repeat(" ", gap))
	}
	var titles []string
	for _, c := range cols {
		titles = append(titles, stHead.Render(c.title))
	}
	out := []string{strings.Repeat(" ", gutter) + line(titles),
		strings.Repeat(" ", gutter) + stLine.Render(strings.Repeat("─", max(m.width-gutter-1, 1)))}
	h = max(h-2, 1)
	follow(off, cur, h)
	for i := *off; i < min(*off+h, len(rows)); i++ {
		g := "  "
		if i == cur {
			if grabbed {
				g = stGrab.Render(gGrab.in(m.icons)) + " "
			} else {
				g = stAccent.Render(gCursor.in(m.icons)) + " "
			}
		}
		out = append(out, g+line(rows[i]))
	}
	return out
}

func flexMin(cols []col) int {
	for _, c := range cols {
		if c.flex {
			return c.min
		}
	}
	return 0
}

// ---- project ----

// headerBar is the one-line header: mark, title, and an optional right part.
func (m *Model) headerBar(title, right string) string {
	left := stAccent.Render(gMark.in(m.icons)+" hopback") + " " + stLine.Render(gSep.in(m.icons)) + " " + stBold.Render(title)
	if right == "" {
		return " " + left
	}
	space := max(m.width-ansi.StringWidth(left)-ansi.StringWidth(right)-3, 1)
	return " " + left + strings.Repeat(" ", space) + right
}

func (m *Model) viewProject() []string {
	right := ""
	if ps := string(m.view.Snapshot.State.ProjectStatus); ps != "" {
		right = m.statusLabel(ps)
	}
	lines := []string{m.headerBar(m.view.Name, right), m.tabBar(), m.rule()}

	h := m.bodyHeight()
	var body []string
	var hints []hint
	nav := []hint{{"tab", "views"}, {"esc", "projects"}, {"q", "quit"}}
	if m.width < 120 {
		nav = []hint{{"tab", "views"}, {"esc", "back"}, {"q", "quit"}}
	}
	switch {
	case m.choice != nil:
		body, hints = m.viewChoice(), []hint{{"↑↓", "choose"}, {"enter", "set"}, {"esc", "cancel"}}
	case m.detail:
		body = window(m.detailLines(), &m.detailOff, h)
		hints = []hint{{"↑↓", "scroll"}, {"esc", "back"}, {"q", "quit"}}
	case m.tab == tabBrief:
		body = m.viewBrief()
		hints = append([]hint{{"↑↓", "choose"}, {"enter", "start"}, {"j k", "scroll"}}, nav...)
	default:
		body = m.viewList(h)
		hints = append([]hint{{"↑↓", "move"}, {"enter", "details"}, {"a", "show all"}}, nav...)
		if m.tab == tabBacklog {
			hints = append([]hint{{"↑↓", "move"}, {"enter", "open"}, {"s", "status"}, {"p", "priority"}, {"space", "reorder"}, {"a", "all"}}, nav...)
			if m.grab != nil {
				hints = []hint{{"↑↓", "move task"}, {"enter", "drop"}, {"esc", "cancel"}}
			}
		}
	}
	lines = append(lines, pad(body, h)...)
	return append(lines, m.footer(m.status, m.statusErr, hints)...)
}

func (m *Model) tabBar() string {
	icons := [numTabs]glyph{gTabBrief, gTabTasks, gTabDecide, gTabFeed}
	var parts []string
	for t := tab(0); t < numTabs; t++ {
		name := tabNames[t]
		if ic := icons[t].in(m.icons); ic != "" {
			name = ic + " " + name
		}
		count := ""
		if n := m.openCount(t); n > 0 {
			c := stMuted
			if t == tabDecisions || t == tabFeedback {
				c = lipgloss.NewStyle().Foreground(cOchre)
			}
			count = " " + c.Render(fmt.Sprint(n))
		}
		if t == m.tab {
			parts = append(parts, stAccent.Underline(true).Render(name)+count)
		} else {
			parts = append(parts, stMuted.Render(name)+count)
		}
	}
	return "  " + strings.Join(parts, "    ")
}

// openCount is the number shown on a tab: open items on that list.
func (m *Model) openCount(t tab) int {
	n := 0
	switch t {
	case tabBacklog:
		for _, x := range m.view.Snapshot.Backlog.Items {
			if x.IsOpen() {
				n++
			}
		}
	case tabDecisions:
		for _, x := range m.view.Snapshot.Decisions.Items {
			if x.Status == "open" {
				n++
			}
		}
	case tabFeedback:
		for _, x := range m.view.Snapshot.Feedback.Items {
			if x.IsOpen() {
				n++
			}
		}
	}
	return n
}

// isHeading reports whether a brief line is a section heading (an unindented
// line in capitals, as brief.Render writes them).
// A heading may end in a lowercase note in brackets: "LAST CHECKPOINT (...)".
func isHeading(line string) bool {
	head, _, _ := strings.Cut(line, " (")
	return head != "" && head[0] != ' ' && strings.ToUpper(head) == head && strings.ContainsAny(head, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

func (m *Model) viewBrief() []string {
	bh := m.briefHeight()
	all := wrap(m.view.Brief, m.width-2)
	for i, l := range all {
		switch {
		case i == 0 && strings.HasPrefix(l, "! "):
			l = stReview.Render(gReview.in(m.icons) + " " + strings.TrimPrefix(l, "! "))
		case i <= 1 && strings.Contains(l, " · status brief"):
			l = stMuted.Render(l)
		case isHeading(l):
			l = stAccent.Render(l)
		}
		all[i] = " " + l
	}
	lines := pad(window(all, &m.briefOff, bh), bh)
	if len(all) > bh {
		more := fmt.Sprintf(" %d–%d of %d ", m.briefOff+1, min(m.briefOff+bh, len(all)), len(all))
		lines = append(lines, stLine.Render(strings.Repeat("─", max(m.width-runeLen(more)-1, 1)))+stMuted.Render(more))
	} else {
		lines = append(lines, m.rule())
	}
	icons := map[string]glyph{"build": gBuild, "reopen": gReopen, "concierge": gConcierge}
	for i, a := range m.view.Actions {
		label := a.Label
		if ic := icons[a.Kind].in(m.icons); ic != "" {
			label = ic + "  " + label
		}
		if i == m.actCur {
			lines = append(lines, stAccent.Render(gCursor.in(m.icons)+" "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	return lines
}

// muted styles s, keeping an empty string empty.
func muted(s string) string {
	if s == "" {
		return ""
	}
	return stMuted.Render(s)
}

func ago(t time.Time) string { return brief.Ago(time.Now(), t) }

func (m *Model) viewList(h int) []string {
	t := m.tab
	var cols []col
	var rows [][]string
	switch t {
	case tabBacklog:
		cols = []col{
			{title: "ID", width: 5},
			{title: "Status", width: 13},
			{title: "Priority", width: 8},
			{title: "Type", width: 13, drop: 2},
			{title: "Title", flex: true, min: 20},
			{title: "Depends on", width: 10, drop: 3, hideEmpty: true},
			{title: "Updated", width: 11, drop: 4},
			{title: "", width: 1, drop: 1, hideEmpty: true},
		}
		tasks := m.tasks()
		launchWidth := 0
		labels := make([]string, len(tasks))
		for i, x := range tasks {
			labels[i] = m.launchLabel(x.ID)
			launchWidth = max(launchWidth, ansi.StringWidth(labels[i]))
		}
		if launchWidth > 0 {
			cols[1].drop = 1
			cols[2].drop = 2
			cols[3].drop = 3
			cols[4].min = 10
			cols = append(cols, col{title: "Harness / Model / Effort", width: min(launchWidth, max(20, m.width-22))})
		}
		for i, x := range tasks {
			title := x.Title
			switch {
			case i == m.cur[t] && m.grab != nil:
				title = stGrab.Render(title)
			case i == m.cur[t]:
				title = stBold.Render(title)
			case !x.IsOpen():
				title = stMuted.Render(title)
			}
			flag := ""
			if x.NeedsReview != nil {
				flag = stReview.Render(gReview.in(m.icons))
			}
			rows = append(rows, []string{stMuted.Render(x.ID), m.statusLabel(string(x.Status)), m.priorityLabel(string(x.Priority)),
				m.kindLabel(string(x.Type)), title, muted(strings.Join(x.DependsOn, ",")), stMuted.Render(ago(x.UpdatedAt)), flag, muted(labels[i])})
		}
	case tabDecisions:
		cols = []col{
			{title: "ID", width: 5},
			{title: "Status", width: 12},
			{title: "Decision", flex: true, min: 20},
			{title: "Recorded", width: 11, drop: 1},
		}
		for i, x := range m.decisions() {
			title := x.Title
			if i == m.cur[t] {
				title = stBold.Render(title)
			}
			rows = append(rows, []string{stMuted.Render(x.ID), m.statusLabel(string(x.Status)), title, stMuted.Render(ago(x.CreatedAt))})
		}
	case tabFeedback:
		cols = []col{
			{title: "ID", width: 5},
			{title: "Type", width: 10},
			{title: "Status", width: 12},
			{title: "In their words", flex: true, min: 20},
			{title: "About", width: 10, drop: 2, hideEmpty: true},
			{title: "Recorded", width: 11, drop: 1},
		}
		for i, x := range m.feedback() {
			text, _, _ := strings.Cut(x.Text, "\n")
			if i == m.cur[t] {
				text = stBold.Render(text)
			}
			rows = append(rows, []string{stMuted.Render(x.ID), m.kindLabel(string(x.Type)), m.statusLabel(string(x.Status)), text,
				muted(strings.Join(x.About, ",")), stMuted.Render(ago(x.CreatedAt))})
		}
	}
	if len(rows) == 0 {
		what := map[tab]string{tabBacklog: "tasks", tabDecisions: "decisions", tabFeedback: "feedback"}[t]
		if m.showAll[t] {
			return []string{"", "  No " + what + " yet."}
		}
		return []string{"", "  No open " + what + ". Press " + stAccent.Render("a") + " to show closed ones too."}
	}
	return m.table(cols, rows, m.cur[t], m.grab != nil, &m.off[t], h)
}

func (m *Model) viewChoice() []string {
	c := m.choice
	title := c.taskID
	if t := m.taskByID(c.taskID); t != nil {
		title += "  " + t.Title
	}
	var opts []string
	for i, o := range c.options {
		label := m.priorityLabel(o)
		if c.field == "status" {
			label = m.statusLabel(o)
		}
		if i == c.cur {
			opts = append(opts, stAccent.Render(gCursor.in(m.icons))+" "+label)
		} else {
			opts = append(opts, "  "+label)
		}
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cMoss).Padding(0, 2).
		Render(stBold.Render("Set "+c.field) + "\n" + stMuted.Render(cut(title, max(m.width-12, 10))) + "\n\n" + strings.Join(opts, "\n"))
	out := []string{""}
	for _, l := range strings.Split(box, "\n") {
		out = append(out, "  "+l)
	}
	return out
}

func day(t time.Time) string { return t.Local().Format("2006-01-02") }

// detailLines is the detail page for the selected row, styled and wrapped.
func (m *Model) detailLines() []string {
	w := m.width - 4
	out := []string{""}
	add := func(lines ...string) {
		for _, l := range lines {
			out = append(out, "  "+l)
		}
	}
	block := func(label, text string, st lipgloss.Style) {
		if strings.TrimSpace(text) == "" {
			return
		}
		add("", st.Render(label))
		add(wrap(text, w)...)
	}
	meta := func(parts ...string) {
		var kept []string
		for _, p := range parts {
			if p != "" {
				kept = append(kept, p)
			}
		}
		add(strings.Join(kept, "   "))
	}
	switch m.tab {
	case tabBacklog:
		ts := m.tasks()
		if m.cur[tabBacklog] >= len(ts) {
			return nil
		}
		t := ts[m.cur[tabBacklog]]
		add(stMuted.Render(t.ID)+"  "+stBold.Render(t.Title), "")
		meta(m.statusLabel(string(t.Status)), m.priorityLabel(string(t.Priority)), m.kindLabel(string(t.Type)), stMuted.Render(fmt.Sprintf("rank %d", t.Rank)))
		if len(t.DependsOn) > 0 {
			add(stMuted.Render("Depends on ") + strings.Join(t.DependsOn, ", "))
		}
		dates := "Created " + day(t.CreatedAt) + ", updated " + day(t.UpdatedAt)
		if t.CompletedAt != nil {
			dates += ", completed " + day(*t.CompletedAt)
		}
		add(stMuted.Render(dates + "; " + string(t.Origin) + ", recorded by " + orDash(t.RecordedBy)))
		if t.NeedsReview != nil {
			block(gReview.in(m.icons)+" Needs review", t.NeedsReview.Reason, stReview)
		}
		block("Description", t.Description, stAccent)
	case tabDecisions:
		ds := m.decisions()
		if m.cur[tabDecisions] >= len(ds) {
			return nil
		}
		d := ds[m.cur[tabDecisions]]
		add(stMuted.Render(d.ID)+"  "+stBold.Render(d.Title), "")
		dates := "Recorded " + day(d.CreatedAt)
		if d.DecidedAt != nil {
			dates += ", decided " + day(*d.DecidedAt)
		}
		meta(m.statusLabel(string(d.Status)), stMuted.Render(dates))
		if d.Supersedes != "" {
			add(stMuted.Render("Supersedes ") + d.Supersedes)
		}
		block("Context", d.Context, stAccent)
		if len(d.Options) > 0 {
			add("", stAccent.Render("Options"))
			for _, o := range d.Options {
				add(wrap("• "+o.Name+optSuffix(o), w)...)
			}
		}
		block("Decision", d.Decision, stAccent)
		block("Rationale", d.Rationale, stAccent)
	case tabFeedback:
		fs := m.feedback()
		if m.cur[tabFeedback] >= len(fs) {
			return nil
		}
		f := fs[m.cur[tabFeedback]]
		add(stMuted.Render(f.ID)+"  "+m.kindLabel(string(f.Type)), "")
		meta(m.statusLabel(string(f.Status)), stMuted.Render("Recorded "+day(f.CreatedAt)+", updated "+day(f.UpdatedAt)))
		if len(f.About) > 0 {
			add(stMuted.Render("About ") + strings.Join(f.About, ", "))
		}
		if len(f.ConvertedTo) > 0 {
			add(stMuted.Render("Became ") + strings.Join(f.ConvertedTo, ", "))
		}
		block("In their words", f.Text, stAccent)
		block("Answer", f.Answer, stAccent)
		block("Note", f.Note, stAccent)
	}
	return out
}

func optSuffix(o model.Option) string {
	if o.Tradeoffs == "" {
		return ""
	}
	return ": " + o.Tradeoffs
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
