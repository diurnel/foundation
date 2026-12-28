// Package recordunapplied gives Record, as its EventApplier, a value whose
// type has no ApplyEvent method. It must not build.
package recordunapplied

import "github.com/diurnel/foundation/ddd"

// OrderEvent is what an order records.
type OrderEvent interface {
	ddd.EventNamer
	// orderEvent marks a payload as an event of the order.
	orderEvent()
}

// OrderPlaced is an event payload of an order.
type OrderPlaced struct {
	Total int
}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

func (OrderPlaced) orderEvent() {}

// order is an aggregate with no ApplyEvent method.
type order struct {
	ddd.Aggregate[OrderEvent]
}

// Record gives the order to Record as its EventApplier, which the compiler
// refuses.
func Record() (ddd.Event[OrderEvent], error) {
	o := &order{Aggregate: ddd.NewAggregate[OrderEvent]("order-42", "ordering.Order")}

	return o.Record(o, OrderPlaced{Total: 10})
}
