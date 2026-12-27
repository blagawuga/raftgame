package tea

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	bt "github.com/charmbracelet/bubbletea"

	"github.com/blagawuga/raftgame/internal/level"
	"github.com/blagawuga/raftgame/internal/state"
)

// newTestModel builds a model with a fake check runner, so a keypress can
// start the check state machine without launching a child process.
func newTestModel(t *testing.T, st *state.State) *Model {
	t.Helper()
	root, err := level.ResolveRoot()
	if err != nil {
		t.Fatalf("ResolveRoot: %v", err)
	}
	if st == nil {
		st = state.New()
	}
	m := New(st, filepath.Join(t.TempDir(), "state.json"), root)
	m.width, m.height = 100, 40
	m.runCheck = func(string) <-chan level.Event {
		ch := make(chan level.Event)
		close(ch)
		return ch
	}
	return m
}

func send(t *testing.T, m *Model, msg bt.Msg) (*Model, bt.Cmd) {
	t.Helper()
	model, cmd := m.Update(msg)
	got, ok := model.(*Model)
	if !ok {
		t.Fatalf("Update returned %T, want *Model", model)
	}
	return got, cmd
}

func runeKey(s string) bt.KeyMsg {
	return bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune(s)}
}

func TestMapListsFiveLevels(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenMap

	view := m.View()
	for _, l := range level.All() {
		if !strings.Contains(view, l.Title) {
			t.Errorf("map is missing level %q", l.Title)
		}
	}
	if !strings.Contains(view, "0/5") {
		t.Errorf("map does not show 0/5 progress:\n%s", view)
	}
	if !strings.Contains(view, "XP") || !strings.Contains(view, "streak") {
		t.Errorf("map does not keep XP/streak visible")
	}
}

func TestBootSkipsToMap(t *testing.T) {
	m := newTestModel(t, nil)
	if m.screen != screenBoot {
		t.Fatalf("new model starts on %v, want boot", m.screen)
	}
	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeySpace})
	if m.screen != screenMap {
		t.Fatalf("space did not skip boot; screen = %v", m.screen)
	}
}

func TestBootAnimatesThenAdvances(t *testing.T) {
	m := newTestModel(t, nil)
	for i := 0; i < len(bootLines)+2; i++ {
		m, _ = send(t, m, tickMsg(time.Now()))
	}
	if m.screen != screenMap {
		t.Fatalf("boot did not advance to map after ticking; screen = %v", m.screen)
	}
}

func TestMovingDownChangesCursor(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenMap
	if m.cursor != 0 {
		t.Fatalf("cursor starts at %d, want 0", m.cursor)
	}

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyDown})
	if m.cursor != 1 {
		t.Fatalf("down moved cursor to %d, want 1", m.cursor)
	}
	m, _ = send(t, m, runeKey("j"))
	if m.cursor != 2 {
		t.Fatalf("j moved cursor to %d, want 2", m.cursor)
	}
	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyUp})
	if m.cursor != 1 {
		t.Fatalf("up moved cursor to %d, want 1", m.cursor)
	}
}

func TestEnterOpensLevel(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenMap
	m.cursor = 2

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEnter})
	if m.screen != screenLevel || m.current != 2 {
		t.Fatalf("enter gave screen=%v current=%d, want level 3", m.screen, m.current)
	}
	if !strings.Contains(m.View(), "LEVEL 03/05") {
		t.Fatalf("level screen header missing:\n%s", m.View())
	}
	if !strings.Contains(m.View(), "exercise.go") {
		t.Fatal("level screen does not show the file to edit")
	}
}

func TestCompletedLevelRendersAsDone(t *testing.T) {
	st := state.New()
	st.Complete(1, level.All()[0].Title, 0, time.Now())

	m := newTestModel(t, st)
	m.screen = screenMap
	view := m.View()

	if !strings.Contains(view, "✓") {
		t.Errorf("completed level has no check mark:\n%s", view)
	}
	if !strings.Contains(view, "done") {
		t.Errorf("completed level is not labelled done:\n%s", view)
	}
	if !strings.Contains(view, "1/5") {
		t.Errorf("progress did not advance to 1/5:\n%s", view)
	}
}

func TestCheckPassCelebratesAndAdvancesOnEnter(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenMap
	m.cursor = 0

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEnter}) // level 1
	m, _ = send(t, m, runeKey("c"))
	if !m.running {
		t.Fatal("pressing c did not start a check")
	}
	if !strings.Contains(m.View(), "running the acceptance test") {
		t.Fatal("running state is not visible")
	}

	m, _ = send(t, m, checkLineMsg{line: "--- FAIL: TestAwake"})
	m, _ = send(t, m, checkDoneMsg{passed: true})

	if !m.pass {
		t.Fatal("a passing check did not mark the level passed")
	}
	if !m.state.IsDone(1) {
		t.Fatal("a passing check did not persist completion")
	}
	if m.lastResult.XP != 100 {
		t.Fatalf("pass awarded %d XP, want 100", m.lastResult.XP)
	}
	if m.celebration == 0 {
		t.Fatal("passing did not start a celebration")
	}
	view := m.View()
	if !strings.Contains(view, "LEVEL COMPLETE") || !strings.Contains(view, "+100 XP") {
		t.Fatalf("pass screen is not a celebration:\n%s", view)
	}

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEnter})
	if m.screen != screenLevel || m.current != 1 {
		t.Fatalf("enter after pass gave screen=%v current=%d, want level 2", m.screen, m.current)
	}
}

func TestCheckFailureKeepsPlayerInLevel(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenMap
	m.cursor = 0
	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEnter})
	m, _ = send(t, m, runeKey("c"))

	m, _ = send(t, m, checkLineMsg{line: "Awake() = \"\", want \"I am awake\""})
	m, _ = send(t, m, checkDoneMsg{passed: false})

	if m.pass {
		t.Fatal("a failing check marked the level passed")
	}
	if m.screen != screenLevel {
		t.Fatalf("failure moved to screen %v, want level", m.screen)
	}
	if !strings.Contains(m.View(), "not yet") {
		t.Fatalf("failure is not shown:\n%s", m.View())
	}
	// Enter must not advance on a failed level.
	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEnter})
	if m.current != 0 {
		t.Fatalf("enter advanced after a failure; current = %d", m.current)
	}
}

func TestHintRevealIsPersisted(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenLevel
	m.current = 1

	m, _ = send(t, m, runeKey("h"))
	if !m.hintShown {
		t.Fatal("h did not reveal the hint")
	}
	if m.state.HintsFor(2) != 1 {
		t.Fatalf("hint not recorded; HintsFor(2) = %d", m.state.HintsFor(2))
	}
	if !strings.Contains(m.View(), "HINT") {
		t.Fatal("revealed hint is not rendered")
	}

	// Hiding and showing again in the same visit must not charge twice.
	m, _ = send(t, m, runeKey("h"))
	m, _ = send(t, m, runeKey("h"))
	if m.state.HintsFor(2) != 1 {
		t.Fatalf("hint charged twice; HintsFor(2) = %d", m.state.HintsFor(2))
	}
}

func TestEscGoesBackAndQQuits(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenLevel
	m.current = 2

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEsc})
	if m.screen != screenMap {
		t.Fatalf("esc gave screen %v, want map", m.screen)
	}

	_, cmd := send(t, m, runeKey("q"))
	if cmd == nil {
		t.Fatal("q returned no command")
	}
	if _, ok := cmd().(bt.QuitMsg); !ok {
		t.Fatalf("q returned %T, want QuitMsg", cmd())
	}
}

func TestStatsScreenShowsProgress(t *testing.T) {
	st := state.New()
	st.AddHint(1)
	st.Complete(1, level.All()[0].Title, 1, time.Now())

	m := newTestModel(t, st)
	m.screen = screenMap
	m, _ = send(t, m, runeKey("s"))
	if m.screen != screenStats {
		t.Fatalf("s gave screen %v, want stats", m.screen)
	}

	view := m.View()
	for _, want := range []string{"PLAYER STATS", "75", "first blood", "hints 1"} {
		if !strings.Contains(view, want) {
			t.Errorf("stats screen missing %q:\n%s", want, view)
		}
	}

	m, _ = send(t, m, bt.KeyMsg{Type: bt.KeyEsc})
	if m.screen != screenMap {
		t.Fatalf("esc from stats gave screen %v, want map", m.screen)
	}
}

func TestEveryScreenRenders(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenLevel
	for _, sc := range []screen{screenBoot, screenMap, screenLevel, screenStats} {
		m.screen = sc
		if strings.TrimSpace(m.View()) == "" {
			t.Errorf("screen %v rendered nothing", sc)
		}
	}
}
