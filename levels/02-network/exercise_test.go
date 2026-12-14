package network

import (
	"fmt"
	"sync"
	"testing"
)

// recNode records every message it receives, safely.
type recNode struct {
	name string
	mu   sync.Mutex
	msgs []Message
}

func (r *recNode) Name() string { return r.name }

func (r *recNode) Receive(msg Message) {
	r.mu.Lock()
	r.msgs = append(r.msgs, msg)
	r.mu.Unlock()
}

func (r *recNode) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.msgs)
}

// TestConnect is the acceptance test for level 2.
func TestConnect(t *testing.T) {
	net := NewNet()
	for _, name := range []string{"a", "b", "c"} {
		if err := net.Connect(&recNode{name: name}); err != nil {
			t.Fatalf("Connect(%q) returned %v, want nil", name, err)
		}
	}
	if got, want := net.Count(), 3; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}
}

// TestDuplicateConnect proves a duplicate is a reported error, not a panic.
func TestDuplicateConnect(t *testing.T) {
	net := NewNet()
	if err := net.Connect(&recNode{name: "a"}); err != nil {
		t.Fatalf("first Connect returned %v, want nil", err)
	}

	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("duplicate Connect panicked: %v", r)
			}
		}()
		if err := net.Connect(&recNode{name: "a"}); err == nil {
			t.Fatal("duplicate Connect returned nil error, want non-nil")
		}
	}()

	if got, want := net.Count(), 1; got != want {
		t.Fatalf("Count() after duplicate = %d, want %d", got, want)
	}
}

// TestCountIsConcurrencySafe is run with -race; an unguarded map will fail here.
func TestCountIsConcurrencySafe(t *testing.T) {
	net := NewNet()
	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := net.Connect(&recNode{name: fmt.Sprintf("n%d", i)}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Connect returned %v", err)
	}
	if got, want := net.Count(), n; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}
}
