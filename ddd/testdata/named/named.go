// Package named creates an event from a payload whose type has an
// EventName method. It must build.
package named

import "github.com/diurnel/foundation/ddd"

// OrderPlaced is a payload that names its event.
type OrderPlaced struct {
	ID string
}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

// New creates an event from an OrderPlaced.
func New() (ddd.Event[OrderPlaced], error) {
	return ddd.NewEvent(OrderPlaced{ID: "order-42"})
}
