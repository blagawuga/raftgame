package curriculum

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/blagawuga/raftgame/internal/level"
)

func TestInitWritesEveryLevelAndNoSolutions(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	for _, l := range level.All() {
		for _, name := range []string{"exercise.go", "exercise_test.go"} {
			if _, err := os.Stat(filepath.Join(dir, l.Slug, name)); err != nil {
				t.Errorf("level %d: %v", l.Num, err)
			}
		}
		if _, err := Solution(l.Slug); err != nil {
			t.Errorf("level %d has no reference solution: %v", l.Num, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "solutions")); !os.IsNotExist(err) {
		t.Errorf("solutions were written to the player's folder: %v", err)
	}
}

func TestInitKeepsPlayerCodeAndRefreshesTests(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(dir, "01-wake-up", "exercise.go")
	test := filepath.Join(dir, "01-wake-up", "exercise_test.go")
	for _, p := range []string{mine, test} {
		if err := os.WriteFile(p, []byte("// changed\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(mine); string(got) != "// changed\n" {
		t.Errorf("exercise.go was overwritten:\n%s", got)
	}
	if got, _ := os.ReadFile(test); string(got) == "// changed\n" {
		t.Error("exercise_test.go was not refreshed")
	}
}

// Every shipped level must be solvable from exactly what a player gets.
func TestEveryLevelIsSolvable(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test once per level")
	}
	dir := t.TempDir()
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	for _, l := range level.All() {
		t.Run(l.Slug, func(t *testing.T) {
			levelDir := l.Dir(dir)
			stub, err := level.RunTest(levelDir, nil)
			if err != nil {
				t.Fatal(err)
			}
			if stub.Passed {
				t.Fatal("the untouched stub already passes")
			}
			solution, err := Solution(l.Slug)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(levelDir, "exercise.go"), solution, 0o600); err != nil {
				t.Fatal(err)
			}
			res, err := level.RunTest(levelDir, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Passed {
				t.Fatalf("reference solution fails:\n%s", res.Output)
			}
		})
	}
}
