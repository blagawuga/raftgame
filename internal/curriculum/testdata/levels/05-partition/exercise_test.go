package partition

import (
	"sync"
	"testing"
	"time"
)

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

func (r *recNode) bodies() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.msgs))
	for i, m := range r.msgs {
		out[i], _ = m.Body.(string)
	}
	return out
}

func connectAll(t *testing.T, names ...string) (*Net, map[string]*recNode) {
	t.Helper()
	net := NewNet()
	nodes := make(map[string]*recNode, len(names))
	for _, name := range names {
		n := &recNode{name: name}
		if err := net.Connect(n); err != nil {
			t.Fatalf("Connect(%q) returned %v", name, err)
		}
		nodes[name] = n
	}
	return net, nodes
}

func waitFor(t *testing.T, node *recNode, body string, within time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		for _, b := range node.bodies() {
			if b == body {
				return true
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

// TestPartition is an acceptance test for level 5.
func TestPartition(t *testing.T) {
	net, nodes := connectAll(t, "a", "b", "c", "d")
	if err := net.Partition([]string{"a", "b"}, []string{"c", "d"}); err != nil {
		t.Fatalf("Partition returned %v", err)
	}

	send := func(from, to, body string) {
		t.Helper()
		if err := net.Send(Message{From: from, To: to, Body: body}); err != nil {
			t.Fatalf("Send(%s->%s) returned %v", from, to, err)
		}
	}
	send("a", "b", "within-ab")
	send("c", "d", "within-cd")
	send("a", "c", "across-ac")

	if !waitFor(t, nodes["b"], "within-ab", 2*time.Second) {
		t.Fatal("a->b did not arrive; same-side traffic must still be delivered")
	}
	if !waitFor(t, nodes["d"], "within-cd", 2*time.Second) {
		t.Fatal("c->d did not arrive; same-side traffic must still be delivered")
	}

	// Give the across-partition message every chance to (wrongly) arrive.
	if waitFor(t, nodes["c"], "across-ac", 300*time.Millisecond) {
		t.Fatal("a->c crossed the partition; opposite-side traffic must be dropped")
	}
}

// TestHeal is an acceptance test for level 5.
func TestHeal(t *testing.T) {
	net, nodes := connectAll(t, "a", "b", "c", "d")
	if err := net.Partition([]string{"a", "b"}, []string{"c", "d"}); err != nil {
		t.Fatalf("Partition returned %v", err)
	}
	net.Heal()

	if err := net.Send(Message{From: "a", To: "c", Body: "across-ac"}); err != nil {
		t.Fatalf("Send returned %v", err)
	}
	if !waitFor(t, nodes["c"], "across-ac", 2*time.Second) {
		t.Fatal("message did not arrive after Heal")
	}
}

// TestPartitionValidation is an acceptance test for level 5.
func TestPartitionValidation(t *testing.T) {
	net, _ := connectAll(t, "a", "b", "c", "d")

	if err := net.Partition([]string{"a", "ghost"}, []string{"c", "d"}); err == nil {
		t.Fatal("Partition with an unknown name returned nil, want error")
	}
	if err := net.Partition([]string{"a", "b"}, []string{"b", "c"}); err == nil {
		t.Fatal("Partition with overlapping sets returned nil, want error")
	}
}
