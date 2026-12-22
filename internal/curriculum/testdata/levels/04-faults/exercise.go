package faults

// Message is one unit of communication between nodes.
type Message struct {
	From string
	To   string
	Body any
}

// Node is anything that can join the network and receive a message.
type Node interface {
	Name() string
	Receive(msg Message)
}

// Faults describes how the network misbehaves.
type Faults struct {
	DropPercent int  // 0..100, chance of losing a message
	Duplicate   bool // sometimes (not always) deliver a message twice
	Reorder     bool // delay some messages a few milliseconds so order slips
	Seed        int64
}

// Net is an in-process network with faults.
//
// TODO: store the nodes, the Faults, and a *rand.Rand seeded from Faults.Seed.
type Net struct{}

// NewNet returns a network that misbehaves as described by f.
func NewNet(f Faults) *Net {
	return &Net{}
}

// Connect adds node to the network.
//
// TODO: reject nil, empty names, and duplicates with an error.
func (n *Net) Connect(node Node) error {
	return nil
}

// Send delivers msg subject to the configured faults.
//
// TODO: return immediately (goroutine). Use math/rand.New(rand.NewSource(Seed)),
// never the global rand, and make every random decision before starting the
// delivery goroutine, that is what makes a seed reproducible.
func (n *Net) Send(msg Message) error {
	return nil
}
