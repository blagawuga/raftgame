package exactlyonce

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

// Net is an in-process network.
//
// TODO: store the connected nodes, guarded for concurrent use.
type Net struct{}

// NewNet returns an empty network.
func NewNet() *Net {
	return &Net{}
}

// Connect adds node to the network.
//
// TODO: reject nil, empty names, and duplicates with an error.
func (n *Net) Connect(node Node) error {
	return nil
}

// Send hands msg to the network for delivery.
//
// TODO: look up the recipient, then deliver msg to it exactly once from a
// separate goroutine so Send returns immediately. Unknown recipients are an
// error.
func (n *Net) Send(msg Message) error {
	return nil
}
