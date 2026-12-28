package tea

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/blagawuga/raftgame/internal/state"
)

// ── palette (red/black hacker aesthetic) ────────────────────────────────────

var (
	colRed       = lipgloss.Color("#ff2e3f")
	colRedBright = lipgloss.Color("#ff5c5c")
	colRedDim    = lipgloss.Color("#a31b28")
	colGreen     = lipgloss.Color("#39ff14")
	colYellow    = lipgloss.Color("#ffb000")
	colCyan      = lipgloss.Color("#00e5ff")
	colMagenta   = lipgloss.Color("#ff2ec4")
	colDim       = lipgloss.Color("#7a7a7a")
	colText      = lipgloss.Color("#d8d8d8")
	colWhite     = lipgloss.Color("#ffffff")
)

var (
	styleTitle    = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	styleDim      = lipgloss.NewStyle().Foreground(colDim)
	styleText     = lipgloss.NewStyle().Foreground(colText)
	styleRed      = lipgloss.NewStyle().Foreground(colRedBright)
	styleGreen    = lipgloss.NewStyle().Foreground(colGreen)
	styleYellow   = lipgloss.NewStyle().Foreground(colYellow)
	styleCyan     = lipgloss.NewStyle().Foreground(colCyan)
	styleMagenta  = lipgloss.NewStyle().Foreground(colMagenta)
	styleSelected = lipgloss.NewStyle().Background(colRedDim).Foreground(colWhite).Bold(true)
	styleBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colRedDim).Padding(0, 1)
	styleHintBox  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colYellow).Padding(0, 1)
	stylePassBox  = lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(colGreen).Padding(0, 1)
)

var badgeIcon = map[string]string{
	"first_blood": "🥇",
	"triple":      "🔥",
	"streak_3":    "⚡",
	"no_hints":    "🧠",
	"all_clear":   "🏁",
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

var bootLines = []string{
	"initialising kernel ............... ok",
	"mounting /dev/brain ............... ok",
	"loading goroutine scheduler ....... ok",
	"spawning raft consensus ........... ok",
	"adhd mode ......................... ENABLED",
	"autocomplete ...................... DISABLED",
	"hand-written code only ............ ENFORCED",
	"▸ ACCESS GRANTED",
}

const logo = `
  ██████╗  █████╗ ███████╗████████╗ ██████╗  █████╗ ███╗   ███╗███████╗
  ██╔══██╗██╔══██╗██╔════╝╚══██╔══╝██╔════╝ ██╔══██╗████╗ ████║██╔════╝
  ██████╔╝███████║█████╗     ██║   ██║  ███╗███████║██╔████╔██║█████╗
  ██╔══██╗██╔══██║██╔══╝     ██║   ██║   ██║██╔══██║██║╚██╔╝██║██╔══╝
  ██║  ██║██║  ██║██║        ██║   ╚██████╔╝██║  ██║██║ ╚═╝ ██║███████╗
  ╚═╝  ╚═╝╚═╝  ╚═╝╚═╝        ╚═╝    ╚═════╝ ╚═╝  ╚═╝╚═╝     ╚═╝╚══════╝`

// ── views ───────────────────────────────────────────────────────────────────

// View implements bt.Model.
func (m *Model) View() string {
	switch m.screen {
	case screenBoot:
		return m.viewBoot()
	case screenMap:
		return m.viewMap()
	case screenLevel:
		return m.viewLevel()
	case screenStats:
		return m.viewStats()
	}
	return ""
}

func (m *Model) viewBoot() string {
	var b strings.Builder
	b.WriteString("\n")
	if m.contentWidth() >= 74 {
		b.WriteString(styleTitle.Render(logo) + "\n\n")
	} else {
		b.WriteString(styleTitle.Render("R A F T G A M E") + "\n\n")
	}
	for i := 0; i < m.bootShown && i < len(bootLines); i++ {
		line := bootLines[i]
		st := styleDim
		if strings.Contains(line, "ok") || strings.Contains(line, "GRANTED") {
			st = styleGreen
		}
		if strings.Contains(line, "ADHD") || strings.Contains(line, "DISABLED") || strings.Contains(line, "ENFORCED") {
			st = styleYellow
		}
		b.WriteString("  " + st.Render(line) + "\n")
	}
	b.WriteString("\n" + styleDim.Render("  press space to skip"))
	return b.String()
}

func (m *Model) viewMap() string {
	done, total := m.state.DoneCount(), len(m.levels)
	next := m.nextUndone()

	var b strings.Builder
	b.WriteString(styleTitle.Render("RAFTGAME"))
	b.WriteString(styleDim.Render("  distributed systems in Go"))
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("%s   %s   %s   %s\n\n",
		styleYellow.Render(fmt.Sprintf("⚡ %d XP", m.state.XP)),
		styleMagenta.Render(fmt.Sprintf("🔥 %s streak", state.DaysText(m.state.Streak))),
		styleCyan.Render(fmt.Sprintf("◆ %d/%d", done, total)),
		styleDim.Render("hand-written only"),
	))
	b.WriteString(m.progressBar())
	b.WriteString("\n\n")

	for i, l := range m.levels {
		isDone := m.state.IsDone(l.Num)
		marker, status := "·", "todo"
		switch {
		case isDone:
			marker, status = "✓", "done"
		case i == next:
			marker, status = "▶", "next"
		}
		row := fmt.Sprintf(" %s  %02d   %-18s %4s   %s", marker, l.Num, l.Title, fmt.Sprintf("%dm", l.Par), status)
		if i == m.cursor {
			row = "▌" + row
		} else {
			row = " " + row
		}
		switch {
		case i == m.cursor:
			b.WriteString(styleSelected.Render(clip(row, m.contentWidth())))
		case isDone:
			b.WriteString(styleGreen.Render(row))
		case i == next:
			b.WriteString(styleRed.Render(row))
		default:
			b.WriteString(styleDim.Render(row))
		}
		b.WriteString("\n")
	}

	if m.running {
		b.WriteString("\n" + styleYellow.Render(
			spinnerFrames[m.spinner%len(spinnerFrames)]+
				fmt.Sprintf(" checking level %d … (esc goes back, the result still saves)", m.checkLevel)))
	}

	b.WriteString("\n\n")
	b.WriteString(styleDim.Render("↑/k ↓/j move   enter open   s stats   q quit"))
	b.WriteString(m.noticeLine())
	return b.String()
}

func (m *Model) viewLevel() string {
	l := m.levels[m.current]
	status := "in progress"
	if m.pass || m.state.IsDone(l.Num) {
		status = "complete"
	}

	var b strings.Builder
	b.WriteString(styleTitle.Render(fmt.Sprintf("LEVEL %02d/%02d", l.Num, len(m.levels))))
	b.WriteString(styleText.Render(" · " + l.Title))
	b.WriteString(styleDim.Render(fmt.Sprintf("    ⏱ par %dm   %s", l.Par, status)))
	b.WriteString("\n")
	b.WriteString(styleDim.Render(fmt.Sprintf("  ⚡ %d XP   🔥 %s   ◆ %d/%d levels",
		m.state.XP, state.DaysText(m.state.Streak), m.state.DoneCount(), len(m.levels))))
	b.WriteString("\n\n")

	b.WriteString(m.labelled("GOAL", colYellow, l.Goal))
	b.WriteString(m.labelled("YOU'LL LEARN", colCyan, l.Learn))
	b.WriteString(m.labelled("DONE WHEN", colGreen, l.DoneWhen))
	b.WriteString(m.labelled("STARTER RULE", colMagenta, l.Rule))

	b.WriteString(styleDim.Render("  edit: "+filepath.Join("levels", l.Slug, "exercise.go")+"   [e] open in your editor") + "\n")
	b.WriteString(styleDim.Render("  the acceptance test is exercise_test.go, do not edit it") + "\n\n")

	if m.hintShown {
		b.WriteString(styleHintBox.Render(styleYellow.Render("HINT") + "\n" + wrap(l.Hint, m.contentWidth()-6)))
	} else {
		b.WriteString(styleDim.Render("  [h] reveal hint   (costs 25 XP)"))
	}
	b.WriteString("\n\n")

	switch {
	case m.running:
		b.WriteString(styleYellow.Render(
			spinnerFrames[m.spinner%len(spinnerFrames)]+" running the acceptance test …") + "\n")
		b.WriteString(m.outputBox(m.outputHeight()))
	case m.pass:
		b.WriteString(m.passBox())
		if len(m.output) > 0 {
			b.WriteString("\n" + m.outputBox(4))
		}
	case len(m.output) > 0:
		b.WriteString(styleRed.Render("✗ not yet, fix the first error, then press c") + "\n")
		b.WriteString(m.outputBox(m.outputHeight()))
	default:
		b.WriteString(styleDim.Render("  press c to run the acceptance test"))
	}

	b.WriteString("\n\n")
	b.WriteString(styleDim.Render("c check   e edit   h hint   enter next   esc map   q quit"))
	b.WriteString(m.noticeLine())
	return b.String()
}

func (m *Model) viewStats() string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("PLAYER STATS") + "\n\n")
	b.WriteString(fmt.Sprintf("  %s  %s\n", label("XP", colYellow), styleText.Render(strconv.Itoa(m.state.XP))))
	b.WriteString(fmt.Sprintf("  %s  %s\n", label("LEVELS", colGreen),
		styleText.Render(fmt.Sprintf("%d / %d", m.state.DoneCount(), len(m.levels)))))
	b.WriteString(fmt.Sprintf("  %s  %s\n", label("STREAK", colMagenta),
		styleText.Render(state.DaysText(m.state.Streak))))
	b.WriteString(fmt.Sprintf("  %s  %s\n\n", label("HINTS USED", colCyan), styleText.Render(strconv.Itoa(m.state.HintsUsed))))

	b.WriteString(styleRed.Render("── BADGES ─────────────────────────────") + "\n")
	if len(m.state.Badges) == 0 {
		b.WriteString(styleDim.Render("  none yet, finish a level") + "\n")
	} else {
		for _, bg := range m.state.Badges {
			b.WriteString("  " + styleCyan.Render(badgeLabel(bg)) + "\n")
		}
	}

	b.WriteString("\n" + styleRed.Render("── LEVELS ─────────────────────────────") + "\n")
	for _, l := range m.levels {
		line := fmt.Sprintf("  %02d  %-16s ", l.Num, l.Title)
		if ts, ok := m.state.Completed[strconv.Itoa(l.Num)]; ok {
			line += styleGreen.Render("done " + localTime(ts))
		} else {
			line += styleDim.Render(",")
		}
		if h := m.state.HintsFor(l.Num); h > 0 {
			line += styleDim.Render(fmt.Sprintf("   hints %d", h))
		}
		b.WriteString(line + "\n")
	}

	b.WriteString("\n" + styleRed.Render("── RECENT ─────────────────────────────") + "\n")
	if len(m.state.History) == 0 {
		b.WriteString(styleDim.Render("  no levels completed yet") + "\n")
	} else {
		h := m.state.History
		if len(h) > 8 {
			h = h[len(h)-8:]
		}
		for _, e := range h {
			b.WriteString(fmt.Sprintf("  %s  %-16s %s\n",
				styleDim.Render(fmt.Sprintf("L%02d", e.Level)), e.Title, styleDim.Render(localTime(e.At))))
		}
	}

	b.WriteString("\n" + styleDim.Render("esc/b back   q quit"))
	b.WriteString(m.noticeLine())
	return b.String()
}

// ── view helpers ────────────────────────────────────────────────────────────

func (m *Model) progressBar() string {
	done, total := m.state.DoneCount(), len(m.levels)
	width := 34
	filled, pct := 0, 0
	if total > 0 {
		filled = width * done / total
		pct = 100 * done / total
	}
	bar := styleRed.Render(strings.Repeat("█", filled)) + styleDim.Render(strings.Repeat("░", width-filled))
	return fmt.Sprintf("  %s  %s  %s", bar,
		styleText.Render(fmt.Sprintf("%3d%%", pct)),
		styleDim.Render(fmt.Sprintf("(%d/%d levels)", done, total)))
}

func (m *Model) passBox() string {
	var b strings.Builder
	b.WriteString(styleGreen.Bold(true).Render("✓ LEVEL COMPLETE"))
	if m.lastResult.XP > 0 {
		b.WriteString(styleYellow.Render(fmt.Sprintf("    +%d XP", m.lastResult.XP)))
	}
	if m.lastResult.Streak > 0 {
		label := fmt.Sprintf("🔥 %s streak", state.DaysText(m.lastResult.Streak))
		if m.lastResult.StreakChanged {
			label = "🔥 streak up · " + state.DaysText(m.lastResult.Streak)
		}
		b.WriteString(styleMagenta.Render("    " + label))
	}
	b.WriteString("\n")
	if len(m.lastResult.Badges) > 0 {
		for _, bg := range m.lastResult.Badges {
			b.WriteString(styleCyan.Render(badgeLabel(bg)) + "   ")
		}
		b.WriteString("\n")
	}
	if m.celebration > 0 {
		spark := []string{"✦  ✧  ✦  ✧  ✦", "✧  ✦  ✧  ✦  ✧", "✦  ✧  ✦  ✧  ✦"}
		b.WriteString(styleMagenta.Render(spark[m.celebration%len(spark)]) + "\n")
	}
	b.WriteString(styleText.Render("enter  next level    ·    esc  map"))
	return stylePassBox.Render(b.String())
}

func (m *Model) outputBox(n int) string {
	lines := m.output
	if n < 1 {
		n = 6
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 0 {
		return styleDim.Render("  (no output yet)")
	}
	var b strings.Builder
	for _, ln := range lines {
		b.WriteString(clip(ln, m.contentWidth()-4) + "\n")
	}
	st := styleText
	if !m.pass {
		st = styleRed
	}
	return st.Render(styleBox.Render(strings.TrimRight(b.String(), "\n")))
}

func (m *Model) labelled(name string, c lipgloss.Color, text string) string {
	return "  " + label(name, c) + "\n    " + wrap(text, m.contentWidth()-4) + "\n\n"
}

func (m *Model) noticeLine() string {
	if m.notice == "" {
		return ""
	}
	return "\n" + styleYellow.Render("» "+m.notice)
}

func (m *Model) contentWidth() int {
	w := m.width
	if w == 0 {
		w = 80
	}
	if w < 30 {
		w = 30
	}
	if w > 110 {
		w = 110
	}
	return w - 4
}

func (m *Model) outputHeight() int {
	h := m.height
	if h == 0 {
		h = 30
	}
	n := h - 26
	if n < 4 {
		n = 4
	}
	if n > 14 {
		n = 14
	}
	return n
}

// localTime shows a saved RFC3339 time in the player's time zone.
func localTime(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ts
	}
	return t.Local().Format("Jan 02 15:04")
}

func label(s string, c lipgloss.Color) string {
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
}

func badgeLabel(b string) string {
	icon, ok := badgeIcon[b]
	if !ok {
		icon = "•"
	}
	return icon + " " + strings.ReplaceAll(b, "_", " ")
}

func clip(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	if len(r) > width {
		r = r[:width]
	}
	return string(r)
}

func wrap(s string, width int) string {
	if width < 10 {
		width = 10
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	cur := ""
	for _, w := range words {
		switch {
		case cur == "":
			cur = w
		case len(cur)+1+len(w) <= width:
			cur += " " + w
		default:
			lines = append(lines, cur)
			cur = w
		}
	}
	lines = append(lines, cur)
	return strings.Join(lines, "\n    ")
}
