// Package on subscribes, with On, a handler of one payload type to the
// dispatcher of the event type of an aggregate, with no explicit type
// argument. It must build.
package on

import (
	"context"

	"github.com/diurnel/foundation/ddd"
)

// OrderEvent is the interface of the facts of an order.
type OrderEvent interface {
	ddd.EventNamer
}

// OrderPlaced is an event payload of an order.
type OrderPlaced struct {
	ID string
}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

// Subscribe subscribes a handler of Event[OrderPlaced] to a dispatcher of
// OrderEvent. Both type arguments of On are inferred.
func Subscribe() error {
	dispatcher := ddd.NewEventDispatcher[OrderEvent]()

	return ddd.On(dispatcher, func(_ context.Context, event ddd.Event[OrderPlaced]) error {
		_ = event.Payload().ID

		return nil
	})
}
