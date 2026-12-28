// Package payload reads the payload of an uncommitted event of an
// aggregate as the event type of that aggregate, with no type assertion.
// It must build.
package payload

import "github.com/diurnel/foundation/ddd"

// OrderEvent is what an order records.
type OrderEvent interface {
	ddd.EventNamer
	// Amount returns the amount the event is about.
	Amount() int
}

// OrderPlaced is an event payload of an order.
type OrderPlaced struct {
	Total int
}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

// Amount returns the total of the order that was placed.
func (p OrderPlaced) Amount() int { return p.Total }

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

// Amounts returns the amount of each uncommitted event of an order. Each
// payload is assigned to an OrderEvent and its Amount is called, neither
// with a type assertion.
func Amounts() ([]int, error) {
	o := &order{Aggregate: ddd.NewAggregate[OrderEvent]("order-42", "ordering.Order")}
	if _, err := o.place(10); err != nil {
		return nil, err
	}

	var amounts []int
	for _, event := range o.UncommittedEvents() {
		var payload OrderEvent = event.Payload()

		amounts = append(amounts, payload.Amount())
	}

	return amounts, nil
}
