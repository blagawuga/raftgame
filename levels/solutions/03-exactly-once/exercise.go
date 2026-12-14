package exactlyonce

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
}

func NewNet() *Net {
	return &Net{nodes: make(map[string]Node)}
}

func (n *Net) Connect(node Node) error {
	if node == nil {
		return fmt.Errorf("exactlyonce: cannot connect a nil node")
	}
	name := node.Name()
	if name == "" {
		return fmt.Errorf("exactlyonce: node name must not be empty")
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.nodes == nil {
		n.nodes = make(map[string]Node)
	}
	if _, exists := n.nodes[name]; exists {
		return fmt.Errorf("exactlyonce: node %q is already connected", name)
	}
	n.nodes[name] = node
	return nil
}

func (n *Net) Send(msg Message) error {
	n.mu.RLock()
	dst, ok := n.nodes[msg.To]
	n.mu.RUnlock()
	if !ok {
		return fmt.Errorf("exactlyonce: unknown recipient %q", msg.To)
	}

	// One goroutine per message. Send returns immediately; the receiver gets
	// this message exactly once.
	go dst.Receive(msg)
	return nil
}
