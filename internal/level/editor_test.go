package level

import "testing"

func TestEditorCommandHonoursEnvInOrder(t *testing.T) {
	path := "/tmp/exercise.go"

	t.Setenv("VISUAL", "nvim")
	t.Setenv("EDITOR", "nano")
	if got := EditorCommand(path).Args; len(got) < 2 || got[0] != "nvim" || got[1] != path {
		t.Errorf("VISUAL should win: got %v", got)
	}

	t.Setenv("VISUAL", "")
	if got := EditorCommand(path).Args; len(got) < 2 || got[0] != "nano" || got[1] != path {
		t.Errorf("EDITOR should be used when VISUAL is empty: got %v", got)
	}

	t.Setenv("EDITOR", "")
	if got := EditorCommand(path).Args; len(got) < 2 || got[0] != "vim" {
		t.Errorf("should fall back to vim: got %v", got)
	}
}

func TestEditorCommandSplitsArguments(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "code --wait")

	got := EditorCommand("/tmp/exercise.go").Args
	if len(got) != 3 || got[0] != "code" || got[1] != "--wait" || got[2] != "/tmp/exercise.go" {
		t.Errorf("expected [code --wait <path>], got %v", got)
	}
}
