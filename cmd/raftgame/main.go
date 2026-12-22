// Command raftgame teaches distributed systems by making you write Go.
//
// Usage:
//
//	raftgame                 launch the interactive TUI (needs a terminal)
//	raftgame init [dir]      write the exercises here (default ./levels)
//	raftgame list            list the five levels and progress
//	raftgame check <n>       run level n's acceptance test, save a pass
//	raftgame review <n>      BYOK mentor prose about your code (optional)
//	raftgame --version
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/blagawuga/raftgame/internal/curriculum"
	"github.com/blagawuga/raftgame/internal/level"
	"github.com/blagawuga/raftgame/internal/review"
	"github.com/blagawuga/raftgame/internal/state"
	"github.com/blagawuga/raftgame/internal/tea"
)

// version is set at build time by goreleaser via -ldflags "-X main.version=...".
// `go install pkg@version` applies no ldflags, so the hardcoded default would
// win; resolveVersion prefers the module version the go tool records instead.
var version = "0.1.0"

// cleanSemver matches a bare version like "v0.1.3" or "0.1.3". Local VCS builds
// produce values such as "0.1.3+dirty" or "0.1.3-4-gabc123", which are not
// release versions and must not be displayed.
var cleanSemver = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)

// pickVersion chooses what --version should print. ldflags is authoritative
// when goreleaser stamped it; otherwise a clean module version from build info
// is more truthful than the hardcoded default.
func pickVersion(ldflags, moduleVersion string) string {
	if m := cleanSemver.FindStringSubmatch(moduleVersion); m != nil {
		return m[1]
	}
	return ldflags
}

func resolveVersion(ldflags string) string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ldflags
	}
	return pickVersion(ldflags, bi.Main.Version)
}

func main() {
	version = resolveVersion(version)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		if isTTY() {
			return runTUI(stdout, stderr)
		}
		usage(stdout)
		return 0
	}

	switch args[0] {
	case "init":
		return cmdInit(args[1:], stdout, stderr)
	case "list":
		return cmdList(stdout, stderr)
	case "check":
		return cmdCheck(args[1:], stdout, stderr)
	case "review":
		return cmdReview(args[1:], stdout, stderr)
	case "tui":
		return runTUI(stdout, stderr)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "raftgame %s\n", version)
		return 0
	default:
		fmt.Fprintf(stderr, "raftgame: unknown command %q\n\n", args[0])
		usage(stderr)
		return 2
	}
}

func runTUI(stdout, stderr io.Writer) int {
	if !isTTY() {
		fmt.Fprintln(stderr, "raftgame: the interactive game needs a terminal; try `raftgame list` or `raftgame check 1`")
		return 2
	}
	root, err := level.ResolveRoot()
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}
	st, err := state.Load(state.Path())
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: warning: %v\n", err)
		st = state.New()
	}
	if err := tea.Run(st, state.Path(), root); err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}
	return 0
}

// cmdInit writes the exercises into a folder the player owns.
func cmdInit(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "-")) {
		fmt.Fprintln(stderr, "usage: raftgame init [dir]")
		return 2
	}
	dir := os.Getenv("RAFTGAME_HOME")
	if len(args) == 1 {
		dir = args[0]
	}
	// With no folder named, update the one the game would already use, so init
	// run from inside a level does not start a second, blank copy.
	found := false
	if dir == "" {
		dir = "levels"
		if root, err := level.ResolveRoot(); err == nil {
			dir, found = root, true
		}
	}

	res, err := curriculum.Init(dir)
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: init: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "exercises are in %s (%d files written, %d of yours kept)\n", dir, len(res.Written), len(res.Kept))
	if found || dir == "levels" || dir == os.Getenv("RAFTGAME_HOME") {
		fmt.Fprintln(stdout, "start the game:  raftgame")
		return 0
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	fmt.Fprintf(stdout, "start the game:  set RAFTGAME_HOME=%s, then run raftgame\n", abs)
	return 0
}

func cmdList(stdout, stderr io.Writer) int {
	st, err := state.Load(state.Path())
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: warning: %v\n", err)
	}

	fmt.Fprintf(stdout, "raftgame %s: 5 levels\n\n", version)
	fmt.Fprintf(stdout, "  %-3s %-18s %-8s %s\n", "#", "LEVEL", "PAR", "STATUS")
	for _, l := range level.All() {
		status := "not done"
		if ts, ok := st.Completed[strconv.Itoa(l.Num)]; ok {
			when := ts
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				when = t.Local().Format("2006-01-02")
			}
			status = "done " + when
		}
		fmt.Fprintf(stdout, "  %-3d %-18s %-8s %s\n", l.Num, l.Title, fmt.Sprintf("%d min", l.Par), status)
	}

	fmt.Fprintf(stdout, "\n⚡ %d XP   🔥 %s streak   ◆ %d/5\n",
		st.XP, daysText(st.Streak), st.DoneCount())
	fmt.Fprintf(stdout, "\nstart the game:  raftgame\n")
	fmt.Fprintf(stdout, "check one:       raftgame check <n>\n")
	return 0
}

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	num, ok := parseLevelArg(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: raftgame check <level 1-5>")
		return 2
	}
	lv, found := level.Find(num)
	if !found {
		fmt.Fprintf(stderr, "raftgame: no level %d (there are 5)\n", num)
		return 2
	}
	root, err := level.ResolveRoot()
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}

	fmt.Fprintf(stdout, "checking level %d: %s (%d min par)\n\n", lv.Num, lv.Title, lv.Par)
	res, err := level.RunTest(lv.Dir(root), stdout)
	if err != nil {
		fmt.Fprintf(stderr, "\nraftgame: could not run go test: %v\n", err)
		return 2
	}
	if !res.Passed {
		fmt.Fprintf(stderr, "\nFAIL level %d: %s (%s)\n", lv.Num, lv.Title, res.Duration.Round(time.Millisecond))
		fmt.Fprintf(stderr, "hint: `raftgame review %d` can explain the failure (BYOK, optional)\n", lv.Num)
		return 1
	}

	st, err := state.Load(state.Path())
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: warning: %v\n", err)
		st = state.New()
	}
	c := st.Complete(lv.Num, lv.Title, st.HintsFor(lv.Num), time.Now())
	if err := st.Save(state.Path()); err != nil {
		fmt.Fprintf(stderr, "raftgame: warning: progress not saved: %v\n", err)
	}

	fmt.Fprintf(stdout, "\nPASS level %d: %s\n", lv.Num, lv.Title)
	if c.AlreadyDone {
		fmt.Fprintf(stdout, "already complete · ⚡ %d XP · 🔥 %s\n", st.XP, daysText(st.Streak))
	} else {
		streakNote := "🔥 " + daysText(st.Streak)
		if c.StreakChanged {
			streakNote = "🔥 streak up: " + daysText(st.Streak)
		}
		fmt.Fprintf(stdout, "+%d XP · ⚡ %d XP total · %s\n", c.XP, st.XP, streakNote)
	}
	for _, b := range c.Badges {
		fmt.Fprintf(stdout, "badge: %s\n", strings.ReplaceAll(b, "_", " "))
	}
	fmt.Fprintf(stdout, "progress saved to %s\n", state.Path())
	return 0
}

func cmdReview(args []string, stdout, stderr io.Writer) int {
	num, ok := parseLevelArg(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: raftgame review <level 1-5>")
		return 2
	}
	lv, found := level.Find(num)
	if !found {
		fmt.Fprintf(stderr, "raftgame: no level %d (there are 5)\n", num)
		return 2
	}
	root, err := level.ResolveRoot()
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}

	dir := lv.Dir(root)
	exercise, err := os.ReadFile(filepath.Join(dir, "exercise.go"))
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}

	// The failure text is context for the mentor, not a gate.
	res, _ := level.CaptureTest(dir)

	cfg, err := review.LoadConfig(".")
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: %v\n", err)
		return 2
	}
	if strings.TrimSpace(cfg.Key) == "" {
		fmt.Fprintln(stdout, "review is off: no API key found.")
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "  export RAFTGAME_API_KEY=...        # or put it in .raftgame.toml")
		fmt.Fprintln(stdout, "  optional: RAFTGAME_API_URL, RAFTGAME_MODEL")
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "Nothing leaves this machine unless you set a key.")
		fmt.Fprintln(stdout, "See .raftgame.toml.example. Your file is never modified.")
		return 1
	}

	client := review.NewClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	fmt.Fprintf(stdout, "asking the mentor about level %d: %s …\n\n", lv.Num, lv.Title)
	prose, err := client.Review(ctx, review.Request{
		LevelTitle:  lv.Title,
		LevelLesson: lv.Learn,
		Exercise:    string(exercise),
		Failure:     res.Output,
	})
	if err != nil {
		fmt.Fprintf(stderr, "raftgame: review failed: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, strings.TrimSpace(prose))
	return 0
}

func parseLevelArg(args []string) (int, bool) {
	if len(args) < 1 {
		return 0, false
	}
	n, err := strconv.Atoi(args[0])
	if err != nil {
		return 0, false
	}
	return n, true
}

func daysText(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// isTTY is a var so tests can force the non-interactive path.
var isTTY = func() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `raftgame %s: learn distributed systems by writing Go you can test

USAGE
  raftgame                 launch the interactive game (needs a terminal)
  raftgame init [dir]      write the exercises here (default ./levels)
  raftgame list            list the five levels and your progress
  raftgame check <n>       run one level's acceptance test and save a pass
  raftgame review <n>      optional BYOK mentor prose about your code
  raftgame --version       print the version

PLAYING
  Run raftgame init once, in the folder you want to work in.
  Each level is a Go package in levels/. You edit exercise.go only.
  The acceptance test (exercise_test.go) is not yours to edit.
  Progress, XP, streaks, and badges live in .raftgame-state.json.

PRIVACY
  No telemetry, analytics, crash reporting, or update checks.
  The only outbound request is the review you explicitly ask for, using
  a key from RAFTGAME_API_KEY or .raftgame.toml. No key, no network.

EXIT CODES
  0 pass / success   1 fail or review unavailable   2 usage or runtime error
`, version)
}
