package partition

import (
	"fmt"
	"sync"
)

type Message struct {
	From string
	To   string
	Body any
}

type Node interface {
	Name() string
	Receive(msg Message)
}

type Net struct {
	mu    sync.RWMutex
	nodes map[string]Node
	sides map[string]int
	next  int
}

func NewNet() *Net {
	return &Net{
		nodes: make(map[string]Node),
		sides: make(map[string]int),
	}
}

func (n *Net) Connect(node Node) error {
	if node == nil {
		return fmt.Errorf("partition: cannot connect a nil node")
	}
	name := node.Name()
	if name == "" {
		return fmt.Errorf("partition: node name must not be empty")
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.nodes == nil {
		n.nodes = make(map[string]Node)
	}
	if _, exists := n.nodes[name]; exists {
		return fmt.Errorf("partition: node %q is already connected", name)
	}
	n.nodes[name] = node
	return nil
}

func (n *Net) Send(msg Message) error {
	n.mu.RLock()
	dst, ok := n.nodes[msg.To]
	fromSide, fromKnown := n.sides[msg.From]
	toSide, toKnown := n.sides[msg.To]
	n.mu.RUnlock()
	if !ok {
		return fmt.Errorf("partition: unknown recipient %q", msg.To)
	}

	// A message crosses a partition when both endpoints are members of
	// different sides. Drop it silently, the way a real partition would.
	if fromKnown && toKnown && fromSide != toSide {
		return nil
	}

	go dst.Receive(msg)
	return nil
}

func (n *Net) Partition(a, b []string) error {
	if len(a) == 0 || len(b) == 0 {
		return fmt.Errorf("partition: both sides must be non-empty")
	}
	seen := make(map[string]struct{}, len(a)+len(b))
	for _, name := range a {
		seen[name] = struct{}{}
	}
	for _, name := range b {
		if _, dup := seen[name]; dup {
			return fmt.Errorf("partition: node %q appears on both sides", name)
		}
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	for _, name := range append(append([]string{}, a...), b...) {
		if _, ok := n.nodes[name]; !ok {
			return fmt.Errorf("partition: unknown node %q", name)
		}
	}
	if n.sides == nil {
		n.sides = make(map[string]int)
	}
	left := n.next + 1
	right := n.next + 2
	n.next = right
	for _, name := range a {
		n.sides[name] = left
	}
	for _, name := range b {
		n.sides[name] = right
	}
	return nil
}

func (n *Net) Heal() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sides = make(map[string]int)
	n.next = 0
}
