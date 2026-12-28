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
	"time"

	bt "github.com/charmbracelet/bubbletea"

	"github.com/blagawuga/raftgame/internal/level"
	"github.com/blagawuga/raftgame/internal/state"
)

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

	hintShown   bool
	hintCounted bool

	running     bool
	checkLevel  int
	output      []string
	pass        bool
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
		} else {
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
	m.lastResult = state.Completion{}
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
	m.lastResult = state.Completion{}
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

func (m *Model) nextUndone() int {
	for i, l := range m.levels {
		if !m.state.IsDone(l.Num) {
			return i
		}
	}
	return -1
}
