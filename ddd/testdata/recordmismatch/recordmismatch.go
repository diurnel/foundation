// Package recordmismatch records, on an aggregate, a payload that names
// its event but is not of the event type of that aggregate. It must not
// build.
package recordmismatch

import "github.com/diurnel/foundation/ddd"

// OrderEvent is what an order records.
type OrderEvent interface {
	ddd.EventNamer
	// orderEvent marks a payload as an event of the order.
	orderEvent()
}

// InvoicePaid is an event payload of another aggregate: it names its event
// and is not an OrderEvent.
type InvoicePaid struct {
	Amount int
}

// EventName returns the name of the event.
func (InvoicePaid) EventName() string { return "billing.InvoicePaid" }

// order is an aggregate that applies its events.
type order struct {
	ddd.Aggregate[OrderEvent]
}

// ApplyEvent applies nothing.
func (o *order) ApplyEvent(ddd.Event[OrderEvent]) error { return nil }

// Record records an InvoicePaid on an order, which the compiler refuses.
func Record() (ddd.Event[OrderEvent], error) {
	o := &order{Aggregate: ddd.NewAggregate[OrderEvent]("order-42", "ordering.Order")}

	return o.Record(o, InvoicePaid{Amount: 7})
}
