package wakeup

import "testing"

// TestAwake is the acceptance test for level 1.
// The game runs it for you; editing it is cheating yourself, not the test.
func TestAwake(t *testing.T) {
	const want = "I am awake"
	if got := Awake(); got != want {
		t.Fatalf("Awake() = %q, want %q", got, want)
	}
}
