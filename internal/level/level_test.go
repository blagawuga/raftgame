package level

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAllHasFiveLevels(t *testing.T) {
	got := All()
	if len(got) != 5 {
		t.Fatalf("All() has %d levels, want 5", len(got))
	}
	for i, l := range got {
		if l.Num != i+1 {
			t.Errorf("level %d has Num=%d, want %d", i, l.Num, i+1)
		}
		if l.Slug == "" || l.Title == "" || l.Package == "" || l.Par <= 0 {
			t.Errorf("level %d has incomplete metadata: %+v", i+1, l)
		}
		if l.Goal == "" || l.DoneWhen == "" || l.Rule == "" || l.Hint == "" {
			t.Errorf("level %d is missing prose: %+v", i+1, l)
		}
	}
	if got[0].Slug != "01-wake-up" || got[4].Slug != "05-partition" {
		t.Fatalf("unexpected slugs: %q ... %q", got[0].Slug, got[4].Slug)
	}
}

func TestFind(t *testing.T) {
	l, ok := Find(3)
	if !ok || l.Slug != "03-exactly-once" {
		t.Fatalf("Find(3) = %+v, %v", l, ok)
	}
	if _, ok := Find(99); ok {
		t.Fatal("Find(99) reported a level that does not exist")
	}
}

func TestResolveRootFindsLevels(t *testing.T) {
	root, err := ResolveRoot()
	if err != nil {
		t.Fatalf("ResolveRoot: %v", err)
	}
	if filepath.Base(root) != "levels" {
		t.Fatalf("ResolveRoot = %q, want a levels directory", root)
	}
}

func TestEveryLevelHasExerciseAndTest(t *testing.T) {
	root, err := ResolveRoot()
	if err != nil {
		t.Fatalf("ResolveRoot: %v", err)
	}
	for _, l := range All() {
		for _, name := range []string{"exercise.go", "exercise_test.go"} {
			if _, err := os.Stat(filepath.Join(l.Dir(root), name)); err != nil {
				t.Errorf("level %d is missing %s: %v", l.Num, name, err)
			}
		}
	}
}

// TestRunStreamIsLive proves the streamer reports lines and an exit status
// against a throwaway module, without depending on any shipped level's state.
func TestRunStreamIsLive(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module tmp\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const src = `package tmp

import "testing"

func TestNope(t *testing.T) { t.Fatal("deliberate failure") }
`
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(60 * time.Second)
	ch := RunStream(dir)
	var lines []string
	var done Event
loop:
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				break loop
			}
			if ev.Done {
				done = ev
				break loop
			}
			lines = append(lines, ev.Line)
		case <-deadline:
			t.Fatal("RunStream did not finish within 60s")
		}
	}
	if done.Err != "" {
		t.Fatalf("RunStream reported a runner error: %s", done.Err)
	}
	if done.Passed {
		t.Fatal("deliberately failing test reported as passed")
	}
	if len(lines) == 0 {
		t.Fatal("RunStream produced no output lines")
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "deliberate failure") && !strings.Contains(joined, "FAIL") {
		t.Fatalf("streamed output does not look like a test failure:\n%s", joined)
	}
}

func TestRunTestReportsFailureWithoutRunnerError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module tmp\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const src = `package tmp

import "testing"

func TestNope(t *testing.T) { t.Fatal("nope") }
`
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := RunTest(dir, nil)
	if err != nil {
		t.Fatalf("RunTest returned runner error: %v", err)
	}
	if res.Passed {
		t.Fatal("failing test reported as passed")
	}
	if !strings.Contains(res.Output, "nope") {
		t.Fatalf("output missing failure text:\n%s", res.Output)
	}
}

func TestRaceUnavailable(t *testing.T) {
	for output, want := range map[string]bool{
		"go: -race requires cgo; enable cgo by setting CGO_ENABLED=1\n":                true,
		"# runtime/cgo\ncgo: C compiler \"gcc\" not found: exec: \"gcc\": not found\n": true,
		"--- FAIL: TestX\ngo: -race requires cgo\n":                                    false,
		"-race is not supported on windows/arm64\n":                                    true,
		"# runtime/cgo\ncc1: sorry, unimplemented: 64-bit mode not compiled in\n":      true,
		"go: downloading go1.27.0 (linux/amd64)\ngo: -race requires cgo\n":             true,
		"# tmp\n./exercise.go:3:1: syntax error\n":                                     false,
		"ok  \tx\t0.1s\n": false,
	} {
		if got := raceUnavailable(output); got != want {
			t.Errorf("raceUnavailable(%q) = %v, want %v", output, got, want)
		}
	}
}

// With cgo off, a check still runs and says that races were not checked.
func TestCheckWithoutCompilerStillRuns(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("-race does not need cgo on macOS")
	}
	t.Setenv("CGO_ENABLED", "0")
	dir := t.TempDir()
	for name, src := range map[string]string{
		"go.mod":    "module tmp\n\ngo 1.27\n",
		"x_test.go": "package tmp\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var streamed []string
	passed := false
	for ev := range RunStream(dir) {
		if ev.Done {
			passed = ev.Passed
		} else {
			streamed = append(streamed, ev.Line)
		}
	}
	if !passed {
		t.Fatalf("check did not pass:\n%s", strings.Join(streamed, "\n"))
	}
	if !strings.Contains(strings.Join(streamed, "\n"), "RACE CHECKING IS OFF") {
		t.Fatalf("no warning that race checking was off:\n%s", strings.Join(streamed, "\n"))
	}
}
