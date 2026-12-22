package exactlyonce

import (
	"testing"
	"time"
)

// sinkNode forwards everything it receives into a shared channel.
type sinkNode struct {
	name string
	ch   chan Message
}

func (s *sinkNode) Name() string { return s.name }

func (s *sinkNode) Receive(msg Message) { s.ch <- msg }

// gateNode blocks inside Receive until the test lets it go. It exists so the
// async test can tell "Send returned" apart from "delivery finished".
type gateNode struct {
	name    string
	entered chan struct{}
	release chan struct{}
}

func (g *gateNode) Name() string { return g.name }

func (g *gateNode) Receive(Message) {
	select {
	case g.entered <- struct{}{}:
	case <-g.release:
		return
	}
	<-g.release
}

// TestSendIsAsynchronous is the acceptance test for the "return immediately"
// half of level 3: Receive is still blocked when Send must return.
func TestSendIsAsynchronous(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	node := &gateNode{name: "a", entered: entered, release: release}

	net := NewNet()
	if err := net.Connect(node); err != nil {
		t.Fatalf("Connect returned %v", err)
	}

	done := make(chan struct{})
	go func() {
		_ = net.Send(Message{From: "client", To: "a", Body: "ping"})
		close(done)
	}()

	select {
	case <-done:
		// Send returned. It still has to deliver: wait for Receive to start,
		// but never hang the whole test suite if it never does.
		select {
		case <-entered:
			close(release)
		case <-time.After(2 * time.Second):
			t.Fatal("Send returned but never delivered the message")
		}
	case <-entered:
		// Receive ran on the Send goroutine: synchronous delivery.
		close(release)
		<-done
		t.Fatal("Send blocked until Receive returned; delivery must be asynchronous")
	case <-time.After(2 * time.Second):
		t.Fatal("Send did not return within 2s; delivery must be asynchronous")
	}
}

// TestExactlyOnce is the other half: 100 sends, each arrives once.
func TestExactlyOnce(t *testing.T) {
	const total = 100
	names := []string{"a", "b", "c"}

	delivered := make(chan Message, total*2)
	net := NewNet()
	for _, name := range names {
		if err := net.Connect(&sinkNode{name: name, ch: delivered}); err != nil {
			t.Fatalf("Connect(%q) returned %v", name, err)
		}
	}

	want := map[string]int{}
	for i := 0; i < total; i++ {
		to := names[i%len(names)]
		want[to]++
		if err := net.Send(Message{From: "client", To: to, Body: i}); err != nil {
			t.Fatalf("Send(%d) returned %v", i, err)
		}
	}

	got := map[string][]int{}
	timeout := time.After(5 * time.Second)
	for received := 0; received < total; received++ {
		select {
		case msg := <-delivered:
			body, ok := msg.Body.(int)
			if !ok {
				t.Fatalf("message body has type %T, want int", msg.Body)
			}
			got[msg.To] = append(got[msg.To], body)
		case <-timeout:
			t.Fatalf("timed out after %d/%d messages; Send must deliver every message", received, total)
		}
	}

	for i := 0; i < total; i++ {
		to := names[i%len(names)]
		seen := 0
		for _, body := range got[to] {
			if body == i {
				seen++
			}
		}
		if seen != 1 {
			t.Fatalf("message %d addressed to %q was delivered %d times, want exactly 1", i, to, seen)
		}
	}
	for _, name := range names {
		if len(got[name]) != want[name] {
			t.Fatalf("node %q received %d messages, want %d", name, len(got[name]), want[name])
		}
	}
}
