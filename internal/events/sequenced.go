package events

// Sequenced wraps a transportable event with an assigned sequence number.
// It is itself an Event but not Transportable, ensuring transport mappers
// unwrap to the underlying concrete type.
type Sequenced struct {
	Seq uint64
	T   Transportable
}

func (Sequenced) event() {}
