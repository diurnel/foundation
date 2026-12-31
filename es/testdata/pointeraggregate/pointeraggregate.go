// Package pointeraggregate builds the repository of an aggregate given as a
// pointer type. It must build.
package pointeraggregate

import "github.com/diurnel/foundation/es"

// OrderEvent is a fact of an order.
type OrderEvent interface {
	EventName() string
}

// Order is the aggregate of the orders; its Evolve changes the order it is
// called on.
type Order struct {
	applied int
}

// Evolve applies a fact of an order.
func (o *Order) Evolve(OrderEvent) { o.applied++ }

// New builds the repository of the orders.
func New(store es.EventStore, codec es.Codec) (*es.Repository[*Order, OrderEvent], error) {
	return es.NewAggregateRepository[*Order, OrderEvent]("ordering.Order", func(string) *Order { return &Order{} }, store, codec)
}
