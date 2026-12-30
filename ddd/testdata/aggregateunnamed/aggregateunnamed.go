// Package aggregateunnamed creates an event of an aggregate from a payload
// whose type has no EventName method. It must not build.
package aggregateunnamed

import "github.com/diurnel/foundation/ddd"

// OrderPlaced is a payload that does not name its event.
type OrderPlaced struct {
	ID string
}

// New creates an event of an order from an OrderPlaced, which the compiler
// refuses.
func New() (ddd.Event[OrderPlaced], error) {
	return ddd.NewAggregateEvent(ddd.NewEntity("order-42", "ordering.Order"), OrderPlaced{ID: "order-42"})
}
