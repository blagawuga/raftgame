package tea

import (
	"path/filepath"
	"strings"
	"testing"
)

// The level screen launches the player's own editor on exercise.go and comes
// back when it exits. These tests cover the parts that do not need a terminal.

func TestEditorKeyLaunchesFromLevelScreen(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	m := newTestModel(t, nil)
	m.screen = screenLevel

	_, cmd := send(t, m, runeKey("e"))
	if cmd == nil {
		t.Fatal("pressing e on the level screen returned no command; it should launch the editor")
	}
}

func TestEditorKeyRefusesWhileCheckRuns(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenLevel
	m.running = true

	_, cmd := send(t, m, runeKey("e"))
	if cmd != nil {
		t.Error("pressing e while a check is running should flash, not spawn an editor")
	}
	if !strings.Contains(m.notice, "check") {
		t.Errorf("expected a notice about the running check, got %q", m.notice)
	}
}

func TestLevelScreenAdvertisesTheEditKey(t *testing.T) {
	m := newTestModel(t, nil)
	m.screen = screenLevel

	view := m.View()
	if !strings.Contains(view, "e edit") {
		t.Errorf("level screen does not advertise the e edit key:\n%s", view)
	}
	if !strings.Contains(view, "e") || !strings.Contains(view, filepath.Base("exercise.go")) {
		t.Error("level screen should still name the file to edit")
	}
}
