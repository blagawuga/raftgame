package partition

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

// Net is an in-process network that can be split in two.
//
// TODO: store the nodes and which side of a partition each one is on.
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

// Send delivers msg to its recipient unless a partition stands in the way.
//
// TODO: deliver asynchronously, but silently drop a message whose sender and
// recipient are on different sides of a partition.
func (n *Net) Send(msg Message) error {
	return nil
}

// Partition splits the network: no message may cross from a to b or b to a.
//
// TODO: return an error when a name is unknown or appears in both sets.
func (n *Net) Partition(a, b []string) error {
	return nil
}

// Heal removes every partition.
func (n *Net) Heal() {}
