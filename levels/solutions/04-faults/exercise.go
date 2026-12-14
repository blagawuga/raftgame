package faults

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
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

type Faults struct {
	DropPercent int
	Duplicate   bool
	Reorder     bool
	Seed        int64
}

type Net struct {
	mu     sync.RWMutex
	nodes  map[string]Node
	faults Faults
	rng    *rand.Rand
	sendMu sync.Mutex
}

func NewNet(f Faults) *Net {
	if f.DropPercent < 0 {
		f.DropPercent = 0
	}
	if f.DropPercent > 100 {
		f.DropPercent = 100
	}
	return &Net{
		nodes:  make(map[string]Node),
		faults: f,
		rng:    rand.New(rand.NewSource(f.Seed)),
	}
}

func (n *Net) Connect(node Node) error {
	if node == nil {
		return fmt.Errorf("faults: cannot connect a nil node")
	}
	name := node.Name()
	if name == "" {
		return fmt.Errorf("faults: node name must not be empty")
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.nodes == nil {
		n.nodes = make(map[string]Node)
	}
	if _, exists := n.nodes[name]; exists {
		return fmt.Errorf("faults: node %q is already connected", name)
	}
	n.nodes[name] = node
	return nil
}

func (n *Net) Send(msg Message) error {
	n.mu.RLock()
	dst, ok := n.nodes[msg.To]
	n.mu.RUnlock()
	if !ok {
		return fmt.Errorf("faults: unknown recipient %q", msg.To)
	}

	// Every random decision happens here, in call order, while sendMu is held.
	// That is what makes one seed produce one delivery pattern even though the
	// deliveries themselves run on other goroutines.
	n.sendMu.Lock()
	drop := false
	if n.faults.DropPercent > 0 {
		drop = n.rng.Intn(100) < n.faults.DropPercent
	}
	duplicate := false
	if n.faults.Duplicate {
		duplicate = n.rng.Intn(100) < 10
	}
	var delay time.Duration
	if n.faults.Reorder {
		delay = time.Duration(n.rng.Intn(5)) * time.Millisecond
	}
	n.sendMu.Unlock()

	if drop {
		return nil
	}

	go func() {
		if delay > 0 {
			time.Sleep(delay)
		}
		dst.Receive(msg)
	}()
	if duplicate {
		go func() {
			time.Sleep(time.Millisecond)
			dst.Receive(msg)
		}()
	}
	return nil
}
