// Package record records, on an aggregate, a payload of the event type of
// that aggregate, with the aggregate as the EventApplier. It must build.
package record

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

// order is an aggregate that applies its events through its table.
type order struct {
	ddd.Aggregate[OrderEvent]

	total int
}

// stateChanges is the table of an order.
var stateChanges = ddd.NewStateChanges[OrderEvent](ddd.Apply((*order).placed))

// ApplyEvent applies event through the table.
func (o *order) ApplyEvent(event ddd.Event[OrderEvent]) error {
	return stateChanges.Apply(o, event)
}

// place records that the order was placed.
func (o *order) place(total int) (ddd.Event[OrderEvent], error) {
	return o.Record(o, OrderPlaced{Total: total})
}

// placed applies an OrderPlaced.
func (o *order) placed(event OrderPlaced) { o.total = event.Total }

// Record places a new order.
func Record() (ddd.Event[OrderEvent], error) {
	o := &order{Aggregate: ddd.NewAggregate[OrderEvent]("order-42", "ordering.Order")}

	return o.place(10)
}
