// Package level knows the five exercises: their metadata, where they live on
// disk, and how to run the one acceptance test that decides a pass.
package level

import (
	"fmt"
	"os"
	"path/filepath"
)

// Level is one shipped exercise.
type Level struct {
	Num     int
	Slug    string // directory name, e.g. "02-network"
	Title   string
	Package string // Go package name, e.g. "network"
	Par     int    // par time in minutes

	Goal     string
	Learn    string
	DoneWhen string
	Rule     string
	Hint     string
}

var all = []Level{
	{
		Num: 1, Slug: "01-wake-up", Title: "Wake Up", Package: "wakeup", Par: 15,
		Goal:     "Make Awake() return exactly \"I am awake\".",
		Learn:    "A Go package, a function, and the test loop.",
		DoneWhen: "The acceptance test passes in levels/01-wake-up.",
		Rule:     "Edit only exercise.go. The test is not yours to touch.",
		Hint:     "Return the string \"I am awake\". One line.",
	},
	{
		Num: 2, Slug: "02-network", Title: "The Network", Package: "network", Par: 60,
		Goal:     "Build a network that remembers its nodes and counts them safely.",
		Learn:    "Structs, maps, mutexes, and errors instead of panics.",
		DoneWhen: "3 nodes connect, Count()==3, duplicates error, 8 goroutines stay race-clean.",
		Rule:     "Connect and Count may run concurrently. Guard the map.",
		Hint:     "Net needs a map[string]Node and a sync.RWMutex. Lock in Connect, RLock in Count.",
	},
	{
		Num: 3, Slug: "03-exactly-once", Title: "Exactly Once", Package: "exactlyonce", Par: 45,
		Goal:     "Send returns immediately, and every message arrives exactly once.",
		Learn:    "Goroutines, channels, and asynchronous delivery.",
		DoneWhen: "100 messages to 3 nodes each land once, and Send never waits for Receive.",
		Rule:     "Send must not block on the receiver. A goroutine per message is enough.",
		Hint:     "Look up the node under RLock, then `go dst.Receive(msg)` and return nil.",
	},
	{
		Num: 4, Slug: "04-faults", Title: "Faults", Package: "faults", Par: 90,
		Goal:     "Inject drops, duplicates and reordering without giving up reproducibility.",
		Learn:    "Fault injection and why determinism needs a private random source.",
		DoneWhen: "Drops, duplicates and reordering happen only when asked, and one seed repeats exactly.",
		Rule:     "Use rand.New(rand.NewSource(Seed)). Never the global rand.",
		Hint:     "Decide drop/duplicate/reorder under one mutex inside Send, before the goroutine starts.",
	},
	{
		Num: 5, Slug: "05-partition", Title: "Partition", Package: "partition", Par: 60,
		Goal:     "Split the network in two, then heal it.",
		Learn:    "Partition semantics and why CAP exists.",
		DoneWhen: "Same-side traffic arrives, across sides never does, Heal restores it, bad sets error.",
		Rule:     "Track a side id per node. Send drops when both endpoints have sides that differ.",
		Hint:     "Keep map[string]int sideOf. Partition validates names and overlap, then assigns ids.",
	},
}

// All returns the five levels in order.
func All() []Level {
	return append([]Level(nil), all...)
}

// Find looks up a level by number.
func Find(num int) (Level, bool) {
	for _, l := range all {
		if l.Num == num {
			return l, true
		}
	}
	return Level{}, false
}

// Dir is where level l lives under levelsRoot.
func (l Level) Dir(levelsRoot string) string {
	return filepath.Join(levelsRoot, l.Slug)
}

// ResolveRoot finds the levels/ directory. It checks RAFTGAME_HOME first, then
// the current directory and its parents, which is where `raftgame init` puts it.
func ResolveRoot() (string, error) {
	if home := os.Getenv("RAFTGAME_HOME"); home != "" {
		if ok := isRoot(home); ok {
			return home, nil
		}
		return "", fmt.Errorf("RAFTGAME_HOME=%q is missing exercises; run `raftgame init` to add them", home)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	candidates := []string{cwd, filepath.Join(cwd, "levels")}
	for dir := cwd; ; {
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
		candidates = append(candidates, filepath.Join(dir, "levels"))
	}
	for _, c := range candidates {
		if isRoot(c) {
			return c, nil
		}
	}

	return "", fmt.Errorf("could not find levels/; run `raftgame init` in this folder first, or set RAFTGAME_HOME")
}

func isRoot(dir string) bool {
	for _, l := range all {
		info, err := os.Stat(filepath.Join(dir, l.Slug, "exercise.go"))
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}
