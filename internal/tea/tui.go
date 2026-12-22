// Package tea is raftgame's terminal UI: a four-screen, keyboard-driven game.
//
// It is built for people who lose interest in a wall of test output. Every
// screen keeps progress visible (XP, streak, n/5), every key produces a visible
// reaction, a running check shows a spinner and live output, and finishing a
// level triggers a celebration plus a saved badge/streak.
package tea

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/blagawuga/raftgame/internal/level"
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

// ── messages ────────────────────────────────────────────────────────────────

type screen int

const (
	screenBoot screen = iota
	screenMap
	screenLevel
	screenStats
)

type tickMsg time.Time

type checkLineMsg struct{ line string }

// editorDoneMsg comes back when the editor we launched from level screen exits.
type editorDoneMsg struct{ err error }

type checkDoneMsg struct {
	passed bool
	err    string
}

// Model is the whole game.
type Model struct {
	screen screen
	width  int
	height int

	levels     []level.Level
	state      *state.State
	statePath  string
	levelsRoot string

	cursor  int
	current int

	bootShown int
	bootDone  bool

	hintShown   bool
	hintCounted bool

	running     bool
	checkLevel  int
	output      []string
	pass        bool
	passXP      int
	passBadges  []string
	celebration int
	spinner     int
	lastResult  state.Completion

	notice    string
	noticeTTL int

	ticking  bool
	runCheck func(string) <-chan level.Event
	checkCh  <-chan level.Event
}

// New returns a model ready to run. statePath is where progress is saved;
// levelsRoot is the directory holding 01-wake-up ... 05-partition.
func New(st *state.State, statePath, levelsRoot string) *Model {
	if st == nil {
		st = state.New()
	}
	m := &Model{
		screen:     screenBoot,
		levels:     level.All(),
		state:      st,
		statePath:  statePath,
		levelsRoot: levelsRoot,
		runCheck:   level.RunStream,
		ticking:    true,
	}
	m.cursor = m.nextUndone()
	if m.cursor < 0 {
		m.cursor = 0
	}
	return m
}

// Run starts the interactive game.
func Run(st *state.State, statePath, levelsRoot string) error {
	p := bt.NewProgram(New(st, statePath, levelsRoot), bt.WithAltScreen())
	_, err := p.Run()
	return err
}

// Init implements bt.Model.
func (m *Model) Init() bt.Cmd { return tickCmd() }

func tickCmd() bt.Cmd {
	return bt.Tick(120*time.Millisecond, func(t time.Time) bt.Msg { return tickMsg(t) })
}

// Update implements bt.Model.
func (m *Model) Update(msg bt.Msg) (bt.Model, bt.Cmd) {
	switch msg := msg.(type) {
	case bt.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		return m, m.onTick()

	case checkLineMsg:
		m.output = append(m.output, msg.line)
		if len(m.output) > 400 {
			m.output = m.output[len(m.output)-400:]
		}
		return m, waitCmd(m.checkCh)

	case checkDoneMsg:
		return m, m.finishCheck(msg)

	case editorDoneMsg:
		if msg.err != nil {
			m.flash("editor exited with an error: " + msg.err.Error())
		} else {
			m.flash("back in the game, press c to run the acceptance test")
		}
		return m, m.ensureTick()

	case bt.KeyMsg:
		model, cmd := m.handleKey(msg)
		if cmd == nil && model.noticeTTL > 0 {
			cmd = model.ensureTick()
		}
		return model, cmd
	}
	return m, nil
}

func waitCmd(ch <-chan level.Event) bt.Cmd {
	return func() bt.Msg {
		ev, ok := <-ch
		if !ok {
			return checkDoneMsg{passed: false}
		}
		if ev.Done {
			return checkDoneMsg{passed: ev.Passed, err: ev.Err}
		}
		return checkLineMsg{line: ev.Line}
	}
}

func (m *Model) ensureTick() bt.Cmd {
	if m.ticking {
		return nil
	}
	m.ticking = true
	return tickCmd()
}

// onTick drives the boot animation, the running spinner, celebrations, and the
// fade-out of the one-line notice. Nothing else runs in the background.
func (m *Model) onTick() bt.Cmd {
	need := false

	if m.noticeTTL > 0 {
		m.noticeTTL--
		if m.noticeTTL == 0 {
			m.notice = ""
		}
		need = true
	}

	if m.running {
		m.spinner++
		need = true
	}

	if m.celebration > 0 {
		m.celebration++
		if m.celebration > 12 {
			m.celebration = 0
		} else {
			need = true
		}
	}

	if m.screen == screenBoot {
		if m.bootShown < len(bootLines) {
			m.bootShown++
			need = true
		} else if !m.bootDone {
			m.bootDone = true
			m.screen = screenMap
		}
	}

	if need {
		return tickCmd()
	}
	m.ticking = false
	return nil
}

// ── keys ────────────────────────────────────────────────────────────────────

func (m *Model) handleKey(msg bt.KeyMsg) (*Model, bt.Cmd) {
	k := msg.String()

	// q always quits, from anywhere. ctrl+c too.
	if k == "q" || k == "ctrl+c" {
		return m, bt.Quit
	}

	if m.screen == screenBoot {
		// Any key skips the intro. Space is the advertised one.
		m.bootShown = len(bootLines)
		m.bootDone = true
		m.screen = screenMap
		return m, nil
	}

	switch m.screen {
	case screenMap:
		return m.mapKey(k)
	case screenLevel:
		return m.levelKey(k)
	case screenStats:
		switch k {
		case "esc", "b":
			m.screen = screenMap
			m.flash("back at the map")
		default:
			m.flash("esc/b back · q quit")
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) mapKey(k string) (*Model, bt.Cmd) {
	switch k {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		} else {
			m.flash("top of the list")
		}
	case "down", "j":
		if m.cursor < len(m.levels)-1 {
			m.cursor++
		} else {
			m.flash("bottom of the list")
		}
	case "enter":
		if m.running {
			m.flash(fmt.Sprintf("checking level %d: wait for it", m.checkLevel))
			return m, nil
		}
		m.enterLevel(m.cursor)
	case "s":
		m.screen = screenStats
		m.flash("")
	case "esc":
		m.flash("top level, q quits")
	default:
		m.flash("↑/k ↓/j move · enter open · s stats · q quit")
	}
	return m, nil
}

func (m *Model) levelKey(k string) (*Model, bt.Cmd) {
	l := m.levels[m.current]

	switch k {
	case "e":
		if m.running {
			m.flash("a check is running, wait for it")
			return m, nil
		}
		path := filepath.Join(m.levelsRoot, l.Slug, "exercise.go")
		return m, bt.ExecProcess(level.EditorCommand(path), func(err error) bt.Msg {
			return editorDoneMsg{err: err}
		})

	case "c":
		if m.running {
			m.flash("a check is already running")
			return m, nil
		}
		m.startCheck()
		if c := m.ensureTick(); c != nil {
			return m, bt.Batch(waitCmd(m.checkCh), c)
		}
		return m, waitCmd(m.checkCh)

	case "h":
		m.hintShown = !m.hintShown
		if m.hintShown {
			if !m.hintCounted && !m.state.IsDone(l.Num) {
				m.state.AddHint(l.Num)
				m.hintCounted = true
				if err := m.state.Save(m.statePath); err != nil {
					m.flash("could not save hint: " + err.Error())
				} else {
					m.flash("hint revealed, it costs 25 XP")
				}
			} else {
				m.flash("hint revealed")
			}
		} else {
			m.flash("hint hidden")
		}

	case "enter":
		if m.running {
			m.flash("wait for the check to finish")
			return m, nil
		}
		if !m.pass {
			m.flash("pass the check first, press c")
			return m, nil
		}
		m.advance()

	case "esc", "b":
		m.screen = screenMap
		m.cursor = m.current
		m.flash("back at the map")

	default:
		m.flash("c check · e edit · h hint · esc map · q quit")
	}
	return m, nil
}

func (m *Model) startCheck() {
	l := m.levels[m.current]
	m.running = true
	m.checkLevel = m.current
	m.pass = false
	m.passXP = 0
	m.passBadges = nil
	m.celebration = 0
	m.spinner = 0
	m.output = nil
	m.flash("running the acceptance test …")
	m.checkCh = m.runCheck(filepath.Join(m.levelsRoot, l.Slug))
}

func (m *Model) enterLevel(i int) {
	if i < 0 || i >= len(m.levels) {
		return
	}
	m.current = i
	m.screen = screenLevel
	m.hintShown = false
	m.hintCounted = false
	m.output = nil
	m.running = false
	m.celebration = 0
	m.pass = m.state.IsDone(m.levels[i].Num)
	m.passXP = 0
	m.passBadges = nil
	m.flash("press c to run the acceptance test")
}

func (m *Model) advance() {
	next := m.current + 1
	if next >= len(m.levels) {
		m.screen = screenMap
		m.cursor = 0
		m.flash("all five levels complete, you absolute machine")
		return
	}
	m.enterLevel(next)
}

func (m *Model) finishCheck(msg checkDoneMsg) bt.Cmd {
	m.running = false
	if msg.err != "" {
		m.flash("check could not start: " + msg.err)
		return nil
	}

	l := m.levels[m.checkLevel]
	if !msg.passed {
		if m.current == m.checkLevel && m.screen == screenLevel {
			m.pass = false
		}
		m.flash(fmt.Sprintf("level %d: not yet, fix the first error, press c again", l.Num))
		return nil
	}

	c := m.state.Complete(l.Num, l.Title, m.state.HintsFor(l.Num), time.Now())
	if err := m.state.Save(m.statePath); err != nil {
		m.flash("progress not saved: " + err.Error())
	}

	if m.current != m.checkLevel || m.screen != screenLevel {
		m.flash(fmt.Sprintf("level %d complete, saved", l.Num))
		return nil
	}

	m.pass = true
	m.passXP = c.XP
	m.passBadges = c.Badges
	m.lastResult = c
	m.celebration = 1
	m.notice = ""
	m.noticeTTL = 0
	return m.ensureTick()
}

func (m *Model) flash(s string) {
	m.notice = s
	if s == "" {
		m.noticeTTL = 0
		return
	}
	m.noticeTTL = 14
}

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
		styleMagenta.Render(fmt.Sprintf("🔥 %s streak", daysText(m.state.Streak))),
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
		m.state.XP, daysText(m.state.Streak), m.state.DoneCount(), len(m.levels))))
	b.WriteString("\n\n")

	b.WriteString(m.labelled("GOAL", colYellow, l.Goal))
	b.WriteString(m.labelled("YOU'LL LEARN", colCyan, l.Learn))
	b.WriteString(m.labelled("DONE WHEN", colGreen, l.DoneWhen))
	b.WriteString(m.labelled("STARTER RULE", colMagenta, l.Rule))

	b.WriteString(styleDim.Render("  edit: " + filepath.Join("levels", l.Slug, "exercise.go") + "   [e] open in your editor") + "\n")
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
		styleText.Render(daysText(m.state.Streak))))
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
			when := ts
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				when = t.Local().Format("Jan 02 15:04")
			}
			line += styleGreen.Render("done " + when)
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
			when := e.At
			if t, err := time.Parse(time.RFC3339, e.At); err == nil {
				when = t.Local().Format("Jan 02 15:04")
			}
			b.WriteString(fmt.Sprintf("  %s  %-16s %s\n",
				styleDim.Render(fmt.Sprintf("L%02d", e.Level)), e.Title, styleDim.Render(when)))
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
	if m.passXP > 0 {
		b.WriteString(styleYellow.Render(fmt.Sprintf("    +%d XP", m.passXP)))
	}
	if m.lastResult.Streak > 0 {
		label := fmt.Sprintf("🔥 %s streak", daysText(m.lastResult.Streak))
		if m.lastResult.StreakChanged {
			label = "🔥 streak up · " + daysText(m.lastResult.Streak)
		}
		b.WriteString(styleMagenta.Render("    " + label))
	}
	b.WriteString("\n")
	if len(m.passBadges) > 0 {
		for _, bg := range m.passBadges {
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

func (m *Model) nextUndone() int {
	for i, l := range m.levels {
		if !m.state.IsDone(l.Num) {
			return i
		}
	}
	return -1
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

func daysText(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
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
