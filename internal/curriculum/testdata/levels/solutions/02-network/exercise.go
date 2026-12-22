package network

import (
	"errors"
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
		return errors.New("network: cannot connect a nil node")
	}
	name := node.Name()
	if name == "" {
		return errors.New("network: node name must not be empty")
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.nodes == nil {
		n.nodes = make(map[string]Node)
	}
	if _, exists := n.nodes[name]; exists {
		return fmt.Errorf("network: node %q is already connected", name)
	}
	n.nodes[name] = node
	return nil
}

func (n *Net) Count() int {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return len(n.nodes)
}
