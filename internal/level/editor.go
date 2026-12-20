package level

import (
	"os"
	"os/exec"
	"strings"
)

// EditorCommand builds the command that opens path in the player's editor.
//
// It honours $VISUAL then $EDITOR, and falls back to vim. A value with
// arguments works ("code --wait"), because editors that fork need the wait flag
// or the game would resume before the file is saved.
//
// This lives in internal/level because that package is the only one allowed to
// start a process (see internal/policy).
func EditorCommand(path string) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vim"
	}
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		fields = []string{"vim"}
	}
	args := append(append([]string{}, fields[1:]...), path)
	return exec.Command(fields[0], args...)
}
