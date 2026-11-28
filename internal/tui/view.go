package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

var (
	stTitle = lipgloss.NewStyle().Bold(true)
	stTabOn = lipgloss.NewStyle().Bold(true).Underline(true)
	stFaint = lipgloss.NewStyle().Faint(true)
	stSel   = lipgloss.NewStyle().Bold(true)
	stGrab  = lipgloss.NewStyle().Reverse(true)
	stErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

// bodyHeight is the number of lines between the tab bar and the status line.
func (m *Model) bodyHeight() int { return max(m.height-5, 3) }

// briefHeight leaves room under the brief for the action menu.
func (m *Model) briefHeight() int { return max(m.bodyHeight()-1-len(m.view.Actions), 2) }

func runeLen(s string) int { return len([]rune(s)) }

// cut shortens s to w runes.
func cut(s string, w int) string {
	r := []rune(s)
	if w <= 0 || len(r) <= w {
		return s
	}
	if w <= 3 {
		return string(r[:w])
	}
	return string(r[:w-3]) + "..."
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

func (m *Model) View() string {
	var b strings.Builder
	if m.screen == scrPicker {
		m.viewPicker(&b)
	} else {
		m.viewProject(&b)
	}
	return b.String()
}

func (m *Model) footer(b *strings.Builder, help string) { m.footerWith(b, m.status, help) }

func (m *Model) footerWith(b *strings.Builder, status, help string) {
	switch {
	case status != "" && m.statusErr:
		b.WriteString(stErr.Render(cut(status, m.width)))
	case status != "":
		b.WriteString(cut(status, m.width))
	}
	b.WriteString("\n")
	b.WriteString(stFaint.Render(cut(help, m.width)))
}

func pad(lines []string, h int) []string {
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines
}

func (m *Model) viewPicker(b *strings.Builder) {
	b.WriteString(stTitle.Render("hopback · projects") + "\n\n")
	h := max(m.height-4, 3)
	rows := m.visibleRows()
	var lines []string
	switch {
	case len(m.rows) == 0:
		lines = []string{"No projects yet. Run `hopback init` in a repo."}
	case len(rows) == 0:
		lines = []string{"No project matches the filter."}
	default:
		nameW := 0
		for _, r := range rows {
			nameW = max(nameW, runeLen(r.Name))
		}
		nameW = min(nameW, 30)
		follow(&m.off[0], m.pickCur, h)
		for i, r := range rows {
			var detail string
			switch {
			case r.Missing:
				detail = "(missing)"
			case r.Err != "":
				detail = "(error: " + r.Err + ")"
			default:
				counts := fmt.Sprintf("%d open", r.Open)
				if r.Review > 0 {
					counts += fmt.Sprintf(", %d to review", r.Review)
				}
				detail = fmt.Sprintf("%-8s %-20s %-12s %s", r.Status, counts, r.LastWorked, r.Headline)
			}
			line := cut(fmt.Sprintf("%-*s  %s", nameW, cut(r.Name, nameW), detail), m.width-2)
			if i == m.pickCur {
				line = stSel.Render("> " + line)
			} else {
				line = "  " + line
			}
			lines = append(lines, line)
		}
		end := min(m.off[0]+h, len(lines))
		lines = lines[m.off[0]:end]
	}
	b.WriteString(strings.Join(pad(lines, h), "\n") + "\n")
	help, status := "↑↓ select · enter open · / filter · ctrl+r reload · q quit", m.status
	if m.filtering {
		help, status = "type to filter · enter done · esc clear", "Filter: "+m.filter+"_"
	} else if m.filter != "" && status == "" {
		status = "Filter: " + m.filter + "   (esc clears)"
	}
	m.footerWith(b, status, help)
}

func (m *Model) viewProject(b *strings.Builder) {
	b.WriteString(stTitle.Render(cut("hopback · "+m.view.Name, m.width)) + "\n")
	var tabs []string
	for t := tab(0); t < numTabs; t++ {
		name := fmt.Sprintf("%d %s", t+1, tabNames[t])
		if n := m.openCount(t); n > 0 {
			name += fmt.Sprintf(" (%d)", n)
		}
		if t == m.tab {
			tabs = append(tabs, stTabOn.Render(name))
		} else {
			tabs = append(tabs, stFaint.Render(name))
		}
	}
	b.WriteString(strings.Join(tabs, "   ") + "\n\n")

	h := m.bodyHeight()
	var lines []string
	var help string
	switch {
	case m.choice != nil:
		lines, help = m.viewChoice(), "↑↓ choose · enter set · esc cancel"
	case m.detail:
		lines = window(wrap(m.detailText(), m.width), &m.detailOff, h)
		help = "↑↓ scroll · esc back · q quit"
	case m.tab == tabBrief:
		lines = m.viewBrief()
		help = "↑↓ choose · enter start · j/k pgup/pgdn scroll · tab views · esc projects · q quit"
	default:
		lines = m.viewList(h)
		help = "↑↓ move · enter details · a show all · tab views · esc projects · q quit"
		if m.tab == tabBacklog {
			help = "↑↓ move · enter details · s status · p priority · space move task · a show all · tab views · esc projects · q quit"
			if m.grab != nil {
				help = "↑↓ move task · enter drop · esc cancel"
			}
		}
	}
	b.WriteString(strings.Join(pad(lines, h), "\n") + "\n")
	m.footer(b, help)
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

func (m *Model) viewBrief() []string {
	bh := m.briefHeight()
	lines := pad(window(wrap(m.view.Brief, m.width), &m.briefOff, bh), bh)
	lines = append(lines, "")
	for i, a := range m.view.Actions {
		if i == m.actCur {
			lines = append(lines, stSel.Render("> "+cut(a, m.width-2)))
		} else {
			lines = append(lines, "  "+cut(a, m.width-2))
		}
	}
	return lines
}

func (m *Model) viewList(h int) []string {
	t := m.tab
	var rows []string
	switch t {
	case tabBacklog:
		for _, x := range m.tasks() {
			row := fmt.Sprintf("%-5s %-11s %-6s %s", x.ID, x.Status, x.Priority, x.Title)
			if x.NeedsReview != nil {
				row += "  [review]"
			}
			rows = append(rows, row)
		}
	case tabDecisions:
		for _, x := range m.decisions() {
			rows = append(rows, fmt.Sprintf("%-5s %-10s %s", x.ID, x.Status, x.Title))
		}
	case tabFeedback:
		for _, x := range m.feedback() {
			text, _, _ := strings.Cut(x.Text, "\n")
			rows = append(rows, fmt.Sprintf("%-5s %-8s %-9s %s", x.ID, x.Type, x.Status, text))
		}
	}
	if len(rows) == 0 {
		what := map[tab]string{tabBacklog: "tasks", tabDecisions: "decisions", tabFeedback: "feedback"}[t]
		if m.showAll[t] {
			return []string{"No " + what + " yet."}
		}
		return []string{"No open " + what + ". Press a to show all."}
	}
	follow(&m.off[t], m.cur[t], h)
	var out []string
	for i := m.off[t]; i < min(m.off[t]+h, len(rows)); i++ {
		row := cut(rows[i], m.width-2)
		switch {
		case i == m.cur[t] && m.grab != nil:
			out = append(out, stGrab.Render("= "+row))
		case i == m.cur[t]:
			out = append(out, stSel.Render("> "+row))
		default:
			out = append(out, "  "+row)
		}
	}
	return out
}

func (m *Model) viewChoice() []string {
	c := m.choice
	t := m.taskByID(c.taskID)
	title := c.taskID
	if t != nil {
		title += " " + t.Title
	}
	lines := []string{cut(fmt.Sprintf("Set %s of %s:", c.field, title), m.width), ""}
	for i, o := range c.options {
		if i == c.cur {
			lines = append(lines, stSel.Render("> "+o))
		} else {
			lines = append(lines, "  "+o)
		}
	}
	return lines
}

func day(t time.Time) string { return t.Local().Format("2006-01-02") }

func (m *Model) detailText() string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	block := func(label, text string) {
		if strings.TrimSpace(text) != "" {
			line("\n%s\n%s", label, text)
		}
	}
	switch m.tab {
	case tabBacklog:
		ts := m.tasks()
		if m.cur[tabBacklog] >= len(ts) {
			return ""
		}
		t := ts[m.cur[tabBacklog]]
		line("%s  %s", t.ID, t.Title)
		line("%s · %s priority · %s · rank %d", t.Type, t.Priority, t.Status, t.Rank)
		if len(t.DependsOn) > 0 {
			line("Depends on: %s", strings.Join(t.DependsOn, ", "))
		}
		line("Origin: %s · recorded by %s", t.Origin, orDash(t.RecordedBy))
		dates := "Created " + day(t.CreatedAt) + " · updated " + day(t.UpdatedAt)
		if t.CompletedAt != nil {
			dates += " · completed " + day(*t.CompletedAt)
		}
		line("%s", dates)
		if t.NeedsReview != nil {
			block("NEEDS REVIEW", t.NeedsReview.Reason)
		}
		block("DESCRIPTION", t.Description)
	case tabDecisions:
		ds := m.decisions()
		if m.cur[tabDecisions] >= len(ds) {
			return ""
		}
		d := ds[m.cur[tabDecisions]]
		line("%s  %s", d.ID, d.Title)
		dates := string(d.Status) + " · created " + day(d.CreatedAt)
		if d.DecidedAt != nil {
			dates += " · decided " + day(*d.DecidedAt)
		}
		line("%s", dates)
		if d.Supersedes != "" {
			line("Supersedes %s", d.Supersedes)
		}
		block("CONTEXT", d.Context)
		if len(d.Options) > 0 {
			var opts []string
			for _, o := range d.Options {
				opts = append(opts, "  - "+o.Name+optSuffix(o))
			}
			block("OPTIONS", strings.Join(opts, "\n"))
		}
		block("DECISION", d.Decision)
		block("RATIONALE", d.Rationale)
	case tabFeedback:
		fs := m.feedback()
		if m.cur[tabFeedback] >= len(fs) {
			return ""
		}
		f := fs[m.cur[tabFeedback]]
		line("%s  %s · %s", f.ID, f.Type, f.Status)
		line("Recorded %s · updated %s", day(f.CreatedAt), day(f.UpdatedAt))
		if len(f.About) > 0 {
			line("About: %s", strings.Join(f.About, ", "))
		}
		if len(f.ConvertedTo) > 0 {
			line("Became: %s", strings.Join(f.ConvertedTo, ", "))
		}
		block("IN THEIR WORDS", f.Text)
		block("ANSWER", f.Answer)
		block("NOTE", f.Note)
	}
	return b.String()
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
