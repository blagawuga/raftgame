package network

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

// Net is an in-process network of nodes.
//
// TODO: give Net somewhere to store nodes, and guard it so Count and Connect
// can be called from many goroutines at once.
type Net struct{}

// NewNet returns an empty network.
func NewNet() *Net {
	return &Net{}
}

// Connect adds node to the network.
//
// TODO: reject a nil node, an empty name, and a name that is already connected
// with a real error. Never panic.
func (n *Net) Connect(node Node) error {
	return nil
}

// Count reports how many nodes are connected.
//
// TODO: return the real count, safe to call while other goroutines Connect.
func (n *Net) Count() int {
	return 0
}
