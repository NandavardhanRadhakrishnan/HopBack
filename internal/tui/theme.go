package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The "trail markers" palette (D-7): blaze colours from hiking trails.
// Colour is kept for state; everything else stays quiet. Each colour has a
// light-background and a dark-background variant.
var (
	cMoss   = lipgloss.AdaptiveColor{Light: "#3F7D2A", Dark: "#7FB069"} // accent, selection, active
	cDone   = lipgloss.AdaptiveColor{Light: "#4F7A3A", Dark: "#6A9955"} // completed
	cOchre  = lipgloss.AdaptiveColor{Light: "#9A6A0C", Dark: "#D9A441"} // in progress, grabbed
	cRust   = lipgloss.AdaptiveColor{Light: "#A33A25", Dark: "#C2553D"} // blocked, errors
	cSignal = lipgloss.AdaptiveColor{Light: "#C2610A", Dark: "#F08A24"} // needs review, only
	cSlate  = lipgloss.AdaptiveColor{Light: "#5B6B78", Dark: "#8A99A6"} // idea, muted text
	cBlue   = lipgloss.AdaptiveColor{Light: "#4D6A8F", Dark: "#8FA6C4"} // planned
	cLine   = lipgloss.AdaptiveColor{Light: "#C5CDD4", Dark: "#3E4850"} // rules and borders
)

var (
	stBold   = lipgloss.NewStyle().Bold(true)
	stMuted  = lipgloss.NewStyle().Foreground(cSlate)
	stLine   = lipgloss.NewStyle().Foreground(cLine)
	stAccent = lipgloss.NewStyle().Foreground(cMoss).Bold(true)
	stErr    = lipgloss.NewStyle().Foreground(cRust).Bold(true)
	stGrab   = lipgloss.NewStyle().Foreground(cOchre).Bold(true)
	stReview = lipgloss.NewStyle().Foreground(cSignal).Bold(true)
	stHead   = lipgloss.NewStyle().Foreground(cSlate).Bold(true)
)

// IconSet chooses the glyphs: Nerd Font icons, plain Unicode symbols that
// every console font has, or ASCII.
type IconSet string

const (
	IconsNerd    IconSet = "nerd"
	IconsUnicode IconSet = "unicode"
	IconsASCII   IconSet = "ascii"
)

// ParseIcons reads a HOPBACK_ICONS value; anything unknown means Nerd icons.
func ParseIcons(s string) IconSet {
	switch IconSet(strings.ToLower(strings.TrimSpace(s))) {
	case IconsUnicode:
		return IconsUnicode
	case IconsASCII:
		return IconsASCII
	}
	return IconsNerd
}

// glyph is one icon in its three forms: nerd, unicode, ascii.
type glyph [3]string

func (g glyph) in(set IconSet) string {
	switch set {
	case IconsUnicode:
		return g[1]
	case IconsASCII:
		return g[2]
	}
	return g[0]
}

var (
	gMark      = glyph{"\U000F0907", "↩", "<"} // nf-md-rabbit: hop back
	gCursor    = glyph{"▌", "▌", ">"}
	gGrab      = glyph{"", "↕", "="} // nf-fa-arrows_v
	gReview    = glyph{"", "⚑", "!"} // nf-fa-flag
	gError     = glyph{"", "!", "!"} // nf-fa-warning
	gOK        = glyph{"", "✓", "+"} // nf-fa-check
	gSep       = glyph{"│", "│", "|"}
	gTabBrief  = glyph{"", "", ""}   // nf-fa-book
	gTabTasks  = glyph{"", "", ""}   // nf-fa-tasks
	gTabDecide = glyph{"", "", ""}   // nf-fa-code_fork
	gTabFeed   = glyph{"", "", ""}   // nf-fa-commenting
	gBuild     = glyph{"", "▶", ">"} // nf-fa-play
	gReopen    = glyph{"", "↺", "<"} // nf-fa-history
	gConcierge = glyph{"", "◆", "*"} // nf-fa-comments
	gProject   = glyph{"", "■", "#"} // nf-fa-folder
	gMissing   = glyph{"", "□", "?"} // nf-fa-folder_open
)

var statusGlyph = map[string]glyph{
	"idea":        {"", "◇", "."}, // nf-fa-lightbulb_o
	"planned":     {"", "○", "o"}, // nf-fa-circle_o
	"in_progress": {"", "◐", "~"}, // nf-fa-adjust
	"blocked":     {"", "■", "!"}, // nf-fa-ban
	"completed":   {"", "✓", "+"}, // nf-fa-check_circle
	"cancelled":   {"", "×", "x"}, // nf-fa-times_circle
	// decisions and feedback
	"open":       {"", "○", "o"},
	"decided":    {"", "✓", "+"},
	"superseded": {"", "×", "x"},
	"raised":     {"", "○", "o"},
	"answered":   {"", "✓", "+"},
	"accepted":   {"", "✓", "+"},
	"converted":  {"", "→", ">"}, // nf-fa-exchange
	"dismissed":  {"", "×", "x"},
}

var statusColor = map[string]lipgloss.AdaptiveColor{
	"idea": cSlate, "planned": cBlue, "in_progress": cOchre, "blocked": cRust,
	"completed": cDone, "cancelled": cSlate,
	"open": cOchre, "decided": cDone, "superseded": cSlate,
	"raised": cOchre, "answered": cDone, "accepted": cDone, "converted": cBlue, "dismissed": cSlate,
	"active": cMoss, "paused": cSlate, "archived": cSlate,
}

var priorityGlyph = map[string]glyph{
	"high":   {"", "▲", "^"}, // nf-fa-angle_double_up
	"medium": {"", "◆", "-"}, // nf-fa-angle_up
	"low":    {"", "▽", "v"}, // nf-fa-angle_down
}

var priorityColor = map[string]lipgloss.AdaptiveColor{"high": cOchre, "medium": cBlue, "low": cSlate}

var typeGlyph = map[string]glyph{
	"feature":     {"", "", ""}, // nf-fa-star
	"bug":         {"", "", ""}, // nf-fa-bug
	"idea":        {"", "", ""}, // nf-fa-lightbulb_o
	"improvement": {"", "", ""}, // nf-fa-wrench
	"tech-debt":   {"", "", ""}, // nf-fa-cogs
	"research":    {"", "", ""}, // nf-fa-search
	"experiment":  {"", "", ""}, // nf-fa-flask
	"request":     {"", "", ""}, // nf-fa-comment
	"question":    {"", "", ""}, // nf-fa-question
}

// labelled is an icon and a word in one colour: " in_progress".
func (m *Model) labelled(g glyph, word string, c lipgloss.TerminalColor) string {
	icon := g.in(m.icons)
	text := word
	if icon != "" {
		text = icon + " " + word
	}
	if c == nil {
		return text
	}
	return lipgloss.NewStyle().Foreground(c).Render(text)
}

func (m *Model) statusLabel(s string) string {
	c, ok := statusColor[s]
	if !ok {
		return m.labelled(statusGlyph[s], s, nil)
	}
	return m.labelled(statusGlyph[s], s, c)
}

func (m *Model) priorityLabel(p string) string {
	return m.labelled(priorityGlyph[p], p, priorityColor[p])
}

func (m *Model) kindLabel(t string) string { return m.labelled(typeGlyph[t], t, nil) }

// wordmark is the picker's block-letter HOPBACK, shaded moss to ochre.
var wordmark = [3]string{
	"╻ ╻┏━┓┏━┓┏┓ ┏━┓┏━╸╻┏ ",
	"┣━┫┃ ┃┣━┛┣┻┓┣━┫┃  ┣┻┓",
	"╹ ╹┗━┛╹  ┗━┛╹ ╹┗━╸╹ ╹",
}

var wordmarkShades = []lipgloss.AdaptiveColor{
	{Light: "#3F7D2A", Dark: "#7FB069"},
	{Light: "#4F7F24", Dark: "#93B262"},
	{Light: "#64801F", Dark: "#A6B05A"},
	{Light: "#7A7D18", Dark: "#B9AD52"},
	{Light: "#8A7712", Dark: "#C8AA4A"},
	{Light: "#94700F", Dark: "#D3A745"},
	{Light: "#9A6A0C", Dark: "#D9A441"},
}

func renderWordmark() []string {
	var out []string
	for _, row := range wordmark {
		r := []rune(row)
		var b strings.Builder
		for i := 0; i < len(r); i += 3 {
			end := min(i+3, len(r))
			shade := wordmarkShades[min(i/3, len(wordmarkShades)-1)]
			b.WriteString(lipgloss.NewStyle().Foreground(shade).Bold(true).Render(string(r[i:end])))
		}
		out = append(out, b.String())
	}
	return out
}
