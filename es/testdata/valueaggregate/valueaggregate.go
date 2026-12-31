// Package valueaggregate builds the repository of an aggregate given as a
// type that is not a pointer, whose Evolve would change a copy. It must not
// build.
package valueaggregate

import "github.com/diurnel/foundation/es"

// OrderEvent is a fact of an order.
type OrderEvent interface {
	EventName() string
}

// Order is the aggregate of the orders; its Evolve changes a copy of the
// order it is called on.
type Order struct {
	applied int
}

// Evolve applies a fact of an order to a copy, which is then lost.
func (o Order) Evolve(OrderEvent) { o.applied++ }

// New builds the repository of the orders with Order as the aggregate,
// which the compiler refuses.
func New(store es.EventStore, codec es.Codec) (*es.Repository[Order, OrderEvent], error) {
	return es.NewAggregateRepository[Order, OrderEvent]("ordering.Order", func(string) Order { return Order{} }, store, codec)
}
