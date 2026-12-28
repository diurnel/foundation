// Package unnamed creates an event from a payload whose type has no
// EventName method. It must not build.
package unnamed

import "github.com/diurnel/foundation/ddd"

// OrderPlaced is a payload that does not name its event.
type OrderPlaced struct {
	ID string
}

// New creates an event from an OrderPlaced, which the compiler refuses.
func New() (ddd.Event[OrderPlaced], error) {
	return ddd.NewEvent(OrderPlaced{ID: "order-42"})
}
