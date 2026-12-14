package faults

import (
	"sync/atomic"
	"testing"
	"time"
)

// counterNode counts deliveries without a lock.
type counterNode struct {
	name  string
	count *atomic.Int64
}

func (c *counterNode) Name() string { return c.name }

func (c *counterNode) Receive(Message) { c.count.Add(1) }

func newCounterNode(name string) (*counterNode, *atomic.Int64) {
	var n atomic.Int64
	return &counterNode{name: name, count: &n}, &n
}

func sendMany(t *testing.T, net *Net, to string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if err := net.Send(Message{From: "client", To: to, Body: i}); err != nil {
			t.Fatalf("Send(%d) returned %v", i, err)
		}
	}
}

// waitSettled waits until the delivered count stops moving for 200ms, then
// returns it. Delivery is asynchronous, so a fixed sleep would be a guess.
func waitSettled(t *testing.T, count *atomic.Int64) int64 {
	t.Helper()
	const idle = 200 * time.Millisecond
	deadline := time.Now().Add(5 * time.Second)
	last := count.Load()
	stableSince := time.Now()
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		cur := count.Load()
		if cur != last {
			last = cur
			stableSince = time.Now()
			continue
		}
		if time.Since(stableSince) >= idle {
			return cur
		}
	}
	return count.Load()
}

// TestDrop is an acceptance test for level 4.
func TestDrop(t *testing.T) {
	const total = 200
	node, count := newCounterNode("a")
	net := NewNet(Faults{DropPercent: 50, Seed: 42})
	if err := net.Connect(node); err != nil {
		t.Fatalf("Connect returned %v", err)
	}
	sendMany(t, net, "a", total)

	got := waitSettled(t, count)
	if got == 0 {
		t.Fatalf("delivered 0/%d messages with DropPercent=50; nothing got through", total)
	}
	if got == total {
		t.Fatalf("delivered %d/%d messages with DropPercent=50; nothing was dropped", total, total)
	}
}

// TestNoDropWhenZero is an acceptance test for level 4.
func TestNoDropWhenZero(t *testing.T) {
	const total = 200
	node, count := newCounterNode("a")
	net := NewNet(Faults{DropPercent: 0, Seed: 7})
	if err := net.Connect(node); err != nil {
		t.Fatalf("Connect returned %v", err)
	}
	sendMany(t, net, "a", total)

	if got := waitSettled(t, count); got != total {
		t.Fatalf("delivered %d/%d messages with DropPercent=0, want all", got, total)
	}
}

// TestDeterministic is an acceptance test for level 4: same seed, same pattern.
func TestDeterministic(t *testing.T) {
	const total = 200
	run := func() int64 {
		node, count := newCounterNode("a")
		net := NewNet(Faults{DropPercent: 50, Seed: 12345})
		if err := net.Connect(node); err != nil {
			t.Fatalf("Connect returned %v", err)
		}
		sendMany(t, net, "a", total)
		return waitSettled(t, count)
	}

	first := run()
	second := run()
	if first != second {
		t.Fatalf("same seed produced different delivery counts: %d then %d; use math/rand.New(rand.NewSource(Seed)), not the global rand", first, second)
	}
	if first == 0 || first == total {
		t.Fatalf("delivered %d/%d with DropPercent=50; expected some dropped and some delivered", first, total)
	}
}
