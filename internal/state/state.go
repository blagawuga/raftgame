// Package state stores local progress in one JSON file.
//
// There is no database and no server: a single .raftgame-state.json next to
// where you run the game. Set RAFTGAME_STATE to point somewhere else.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

const fileName = ".raftgame-state.json"

// HistoryEntry is one completed level.
type HistoryEntry struct {
	Level int    `json:"level"`
	Title string `json:"title"`
	At    string `json:"at"`
	Hints int    `json:"hints,omitempty"`
	XP    int    `json:"xp,omitempty"`
}

// State is everything the game remembers between sessions.
type State struct {
	Version int `json:"version"`

	// Completed maps a level number to the RFC3339 time it was finished.
	Completed map[string]string `json:"completed"`

	XP                int            `json:"xp"`
	Level             int            `json:"level"` // number of levels completed
	Streak            int            `json:"streak"`
	LastCompletedDate string         `json:"last_completed_date,omitempty"`
	Badges            []string       `json:"badges"`
	HintsUsed         int            `json:"hints_used"`
	Hints             map[string]int `json:"hints"` // level -> hints revealed
	History           []HistoryEntry `json:"history"`
}

// Completion describes what one level completion earned.
type Completion struct {
	Level         int
	XP            int
	Streak        int
	StreakChanged bool
	Badges        []string // newly earned, in award order
	AlreadyDone   bool
}

// New returns empty progress.
func New() *State {
	return &State{
		Version:   1,
		Completed: map[string]string{},
		Badges:    []string{},
		Hints:     map[string]int{},
		History:   []HistoryEntry{},
	}
}

// Path is the state file for this run.
func Path() string {
	if p := os.Getenv("RAFTGAME_STATE"); p != "" {
		return p
	}
	return fileName
}

// Load reads path, returning empty progress when it does not exist yet.
func Load(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return New(), nil
		}
		return New(), err
	}

	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return New(), fmt.Errorf("state file %s is not valid JSON: %w", path, err)
	}
	s.normalize()
	return &s, nil
}

func (s *State) normalize() {
	if s.Version == 0 {
		s.Version = 1
	}
	if s.Completed == nil {
		s.Completed = map[string]string{}
	}
	if s.Hints == nil {
		s.Hints = map[string]int{}
	}
	if s.Badges == nil {
		s.Badges = []string{}
	}
	if s.History == nil {
		s.History = []HistoryEntry{}
	}
}

// Save writes the state atomically (temp file + rename).
func (s *State) Save(path string) error {
	s.normalize()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".raftgame-state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// MarkDone records level n without touching XP, streaks, or badges.
func (s *State) MarkDone(n int, at time.Time) {
	s.normalize()
	s.Completed[strconv.Itoa(n)] = at.UTC().Format(time.RFC3339)
	s.Level = len(s.Completed)
}

// IsDone reports whether level n was completed.
func (s *State) IsDone(n int) bool {
	_, ok := s.Completed[strconv.Itoa(n)]
	return ok
}

// DoneCount is how many levels are complete.
func (s *State) DoneCount() int {
	return len(s.Completed)
}

// AddHint records that the player revealed the hint for level n.
func (s *State) AddHint(n int) {
	s.normalize()
	s.Hints[strconv.Itoa(n)]++
	s.HintsUsed++
}

// HintsFor is how many times level n's hint was revealed.
func (s *State) HintsFor(n int) int {
	return s.Hints[strconv.Itoa(n)]
}

// HasBadge reports whether b was earned.
func (s *State) HasBadge(b string) bool {
	return slices.Contains(s.Badges, b)
}

// Complete records a finished level and awards XP, streak, and badges.
// Calling it twice for the same level is safe and awards nothing the second time.
func (s *State) Complete(n int, title string, hints int, now time.Time) Completion {
	s.normalize()
	if s.IsDone(n) {
		return Completion{Level: n, Streak: s.Streak, AlreadyDone: true}
	}

	now = now.UTC()
	s.MarkDone(n, now)

	award := max(100-25*hints, 25)
	s.XP += award

	today := now.Format("2006-01-02")
	streakChanged := false
	if s.LastCompletedDate != today {
		yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
		if s.LastCompletedDate == yesterday {
			s.Streak++
		} else {
			s.Streak = 1
		}
		s.LastCompletedDate = today
		streakChanged = true
	}

	earned := []string{}
	earn := func(b string) {
		if !s.HasBadge(b) {
			s.Badges = append(s.Badges, b)
			earned = append(earned, b)
		}
	}
	if s.Level >= 1 {
		earn("first_blood")
	}
	if s.Level >= 3 {
		earn("triple")
	}
	if s.Level >= 5 {
		earn("all_clear")
	}
	if s.Streak >= 3 {
		earn("streak_3")
	}
	if hints == 0 {
		earn("no_hints")
	}

	s.History = append(s.History, HistoryEntry{
		Level: n,
		Title: title,
		At:    now.Format(time.RFC3339),
		Hints: hints,
		XP:    award,
	})

	return Completion{Level: n, XP: award, Streak: s.Streak, StreakChanged: streakChanged, Badges: earned}
}

// DaysText says how long a streak is, e.g. "1 day" or "3 days".
func DaysText(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}
