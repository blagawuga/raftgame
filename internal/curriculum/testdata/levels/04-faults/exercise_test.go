package faults

import (
	"maps"
	"sync"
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

// recorder keeps every body it receives, in arrival order.
type recorder struct {
	mu  sync.Mutex
	got []int
}

func (r *recorder) Name() string { return "a" }

func (r *recorder) Receive(m Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	body, _ := m.Body.(int)
	r.got = append(r.got, body)
}

// deliver sends bodies 0..n-1, gap apart, and returns what arrived, in order,
// once nothing new has arrived for half a second.
func deliver(t *testing.T, f Faults, n int, gap time.Duration) []int {
	t.Helper()
	node := &recorder{}
	net := NewNet(f)
	if err := net.Connect(node); err != nil {
		t.Fatalf("Connect returned %v", err)
	}
	for i := 0; i < n; i++ {
		if err := net.Send(Message{From: "client", To: "a", Body: i}); err != nil {
			t.Fatalf("Send(%d) returned %v", i, err)
		}
		time.Sleep(gap)
	}
	last, since := -1, time.Now()
	deadline := time.Now().Add(5 * time.Second)
	for {
		node.mu.Lock()
		cur := len(node.got)
		node.mu.Unlock()
		if cur != last {
			last, since = cur, time.Now()
		}
		if time.Since(since) >= 500*time.Millisecond || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	node.mu.Lock()
	defer node.mu.Unlock()
	return append([]int(nil), node.got...)
}

func copies(got []int) map[int]int {
	seen := map[int]int{}
	for _, b := range got {
		seen[b]++
	}
	return seen
}

// TestNoFaultsWhenOff: with everything off, each message arrives exactly once.
func TestNoFaultsWhenOff(t *testing.T) {
	const total = 200
	got := deliver(t, Faults{Seed: 7}, total, 0)
	if len(got) != total || len(copies(got)) != total {
		t.Fatalf("got %d deliveries of %d distinct messages, want %d of %d", len(got), len(copies(got)), total, total)
	}
}

// TestDuplicate: some messages arrive twice, none are lost.
func TestDuplicate(t *testing.T) {
	const total = 500
	got := deliver(t, Faults{Duplicate: true, Seed: 7}, total, 0)
	seen := copies(got)
	if len(seen) != total {
		t.Fatalf("%d distinct messages arrived, want all %d", len(seen), total)
	}
	for body, n := range seen {
		if n > 2 {
			t.Fatalf("message %d arrived %d times, want at most 2", body, n)
		}
	}
	if len(got) == total {
		t.Fatal("Duplicate is on but nothing arrived twice")
	}
	if len(got) == 2*total {
		t.Fatal("every message arrived twice; duplicate only some of them")
	}
}

// outOfOrder counts arrivals that overtook an earlier message.
func outOfOrder(got []int) int {
	slips := 0
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			slips++
		}
	}
	return slips
}

// TestOrderKeptWhenReorderOff: messages sent well apart stay in order. A couple
// of slips are allowed for a busy machine.
func TestOrderKeptWhenReorderOff(t *testing.T) {
	got := deliver(t, Faults{Seed: 7}, 100, 2*time.Millisecond)
	if slips := outOfOrder(got); slips > 3 {
		t.Fatalf("Reorder is off but order slipped %d times; only delay messages when it is on", slips)
	}
}

// TestReorder: messages still arrive exactly once, but not in the order sent.
func TestReorder(t *testing.T) {
	const total = 100
	got := deliver(t, Faults{Reorder: true, Seed: 7}, total, 200*time.Microsecond)
	if len(got) != total || len(copies(got)) != total {
		t.Fatalf("got %d deliveries of %d distinct messages, want %d of %d", len(got), len(copies(got)), total, total)
	}
	slips := outOfOrder(got)
	if slips < 3 {
		t.Fatalf("Reorder is on but order slipped only %d times; delay some messages a few milliseconds", slips)
	}
}

// TestDeterministic: one seed loses and duplicates exactly the same messages.
func TestDeterministic(t *testing.T) {
	f := Faults{DropPercent: 50, Duplicate: true, Reorder: true, Seed: 12345}
	first := copies(deliver(t, f, 200, 0))
	second := copies(deliver(t, f, 200, 0))
	if !maps.Equal(first, second) {
		t.Fatal("same seed, different messages delivered; use rand.New(rand.NewSource(Seed)), not the global rand")
	}
}

// TestSeedMatters: a different seed gives a different pattern.
func TestSeedMatters(t *testing.T) {
	first := copies(deliver(t, Faults{DropPercent: 50, Seed: 1}, 200, 0))
	second := copies(deliver(t, Faults{DropPercent: 50, Seed: 2}, 200, 0))
	if maps.Equal(first, second) {
		t.Fatal("seeds 1 and 2 delivered the same messages; decide drops from a source seeded with Seed")
	}
}

// TestSeedMattersForDuplicates: the seed also picks which messages repeat.
func TestSeedMattersForDuplicates(t *testing.T) {
	first := copies(deliver(t, Faults{Duplicate: true, Seed: 1}, 500, 0))
	second := copies(deliver(t, Faults{Duplicate: true, Seed: 2}, 500, 0))
	if maps.Equal(first, second) {
		t.Fatal("seeds 1 and 2 duplicated the same messages; decide duplicates from a source seeded with Seed")
	}
}
