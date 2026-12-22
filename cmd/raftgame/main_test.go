package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blagawuga/raftgame/internal/level"
)

func TestListShowsFiveLevels(t *testing.T) {
	t.Setenv("RAFTGAME_STATE", filepath.Join(t.TempDir(), "state.json"))

	var out, errOut bytes.Buffer
	if code := run([]string{"list"}, &out, &errOut); code != 0 {
		t.Fatalf("list exit = %d, stderr: %s", code, errOut.String())
	}

	got := out.String()
	for _, l := range level.All() {
		if !strings.Contains(got, l.Title) {
			t.Errorf("list is missing %q:\n%s", l.Title, got)
		}
	}
	for _, want := range []string{"5 levels", "PAR", "not done"} {
		if !strings.Contains(got, want) {
			t.Errorf("list is missing %q:\n%s", want, got)
		}
	}
}

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut); code != 0 {
		t.Fatalf("--version exit = %d", code)
	}
	if !strings.HasPrefix(out.String(), "raftgame ") {
		t.Fatalf("--version printed %q", out.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"nonsense"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestBareNonTTYPrintsUsage(t *testing.T) {
	old := isTTY
	isTTY = func() bool { return false }
	defer func() { isTTY = old }()

	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 0 {
		t.Fatalf("bare run exit = %d", code)
	}
	if !strings.Contains(out.String(), "USAGE") {
		t.Fatalf("bare non-TTY run did not print usage:\n%s", out.String())
	}
}

func TestTUIWithoutTTYFailsClearly(t *testing.T) {
	old := isTTY
	isTTY = func() bool { return false }
	defer func() { isTTY = old }()

	var out, errOut bytes.Buffer
	if code := run([]string{"tui"}, &out, &errOut); code != 2 {
		t.Fatalf("tui without a terminal exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "needs a terminal") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestParseLevelArg(t *testing.T) {
	if n, ok := parseLevelArg([]string{"3"}); !ok || n != 3 {
		t.Fatalf("parseLevelArg(3) = %d, %v", n, ok)
	}
	if _, ok := parseLevelArg([]string{"x"}); ok {
		t.Fatal("parseLevelArg(x) accepted a non-number")
	}
	if _, ok := parseLevelArg(nil); ok {
		t.Fatal("parseLevelArg(nil) accepted missing input")
	}
}

func TestInitWritesExercises(t *testing.T) {
	t.Setenv("RAFTGAME_HOME", "")
	dir := filepath.Join(t.TempDir(), "work")
	var out, errs bytes.Buffer
	if code := run([]string{"init", dir}, &out, &errs); code != 0 {
		t.Fatalf("init exited %d: %s", code, errs.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "05-partition", "exercise.go")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "RAFTGAME_HOME=") {
		t.Fatalf("a custom folder needs RAFTGAME_HOME; output:\n%s", out.String())
	}
}

func TestInitInsideALevelReusesTheFolder(t *testing.T) {
	t.Setenv("RAFTGAME_HOME", "")
	root := filepath.Join(t.TempDir(), "levels")
	var out, errs bytes.Buffer
	if code := run([]string{"init", root}, &out, &errs); code != 0 {
		t.Fatalf("init exited %d: %s", code, errs.String())
	}
	t.Chdir(filepath.Join(root, "02-network"))
	if code := run([]string{"init"}, &out, &errs); code != 0 {
		t.Fatalf("second init exited %d: %s", code, errs.String())
	}
	if _, err := os.Stat("levels"); !os.IsNotExist(err) {
		t.Fatalf("init made a second copy inside a level: %v", err)
	}
}
