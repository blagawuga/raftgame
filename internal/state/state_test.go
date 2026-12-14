package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := New()
	s.AddHint(2)
	c := s.Complete(1, "Wake Up", 0, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC))
	if c.XP != 100 || c.Streak != 1 || !c.StreakChanged {
		t.Fatalf("Complete = %+v, want 100 XP, streak 1, streak changed", c)
	}
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.IsDone(1) {
		t.Fatal("level 1 not done after round trip")
	}
	if got.XP != 100 || got.Streak != 1 || got.HintsUsed != 1 {
		t.Fatalf("got XP=%d streak=%d hints=%d", got.XP, got.Streak, got.HintsUsed)
	}
	if len(got.History) != 1 || got.History[0].Title != "Wake Up" {
		t.Fatalf("history = %+v", got.History)
	}
}

func TestMissingFileIsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("Load(missing) returned error: %v", err)
	}
	if s.DoneCount() != 0 || s.XP != 0 {
		t.Fatalf("missing file produced %+v", s)
	}
}

func TestCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err == nil {
		t.Fatal("Load(corrupt) returned nil error")
	}
	if s == nil || s.DoneCount() != 0 {
		t.Fatal("Load(corrupt) should still return usable empty state")
	}
}

func TestCompleteIsIdempotent(t *testing.T) {
	s := New()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	first := s.Complete(1, "Wake Up", 0, now)
	second := s.Complete(1, "Wake Up", 0, now)
	if first.XP != 100 {
		t.Fatalf("first XP = %d, want 100", first.XP)
	}
	if !second.AlreadyDone || second.XP != 0 {
		t.Fatalf("second completion = %+v, want AlreadyDone with 0 XP", second)
	}
	if s.XP != 100 {
		t.Fatalf("XP = %d after double completion, want 100", s.XP)
	}
}

func TestStreakAndBadges(t *testing.T) {
	s := New()
	day1 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	s.Complete(1, "Wake Up", 0, day1)
	c2 := s.Complete(2, "The Network", 0, day1.AddDate(0, 0, 1))
	if c2.Streak != 2 {
		t.Fatalf("streak = %d, want 2", c2.Streak)
	}
	if !c2.StreakChanged {
		t.Fatal("a completion on a new day should report a streak change")
	}
	if !s.HasBadge("first_blood") || !s.HasBadge("no_hints") {
		t.Fatalf("badges = %v, want first_blood and no_hints", s.Badges)
	}

	c3 := s.Complete(3, "Exactly Once", 1, day1.AddDate(0, 0, 2))
	if c3.Streak != 3 {
		t.Fatalf("streak = %d, want 3", c3.Streak)
	}
	if !s.HasBadge("triple") || !s.HasBadge("streak_3") {
		t.Fatalf("badges = %v, want triple and streak_3", s.Badges)
	}
	if c3.XP != 75 {
		t.Fatalf("XP with one hint = %d, want 75", c3.XP)
	}
}

func TestHints(t *testing.T) {
	s := New()
	s.AddHint(2)
	s.AddHint(2)
	if got := s.HintsFor(2); got != 2 {
		t.Fatalf("HintsFor(2) = %d, want 2", got)
	}
	if s.HintsUsed != 2 {
		t.Fatalf("HintsUsed = %d, want 2", s.HintsUsed)
	}
}
