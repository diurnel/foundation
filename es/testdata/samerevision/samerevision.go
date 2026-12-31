// Package samerevision saves a fact of an order under the revision that the
// repository of orders returned. It must build.
package samerevision

import (
	"context"

	"github.com/diurnel/foundation/es"
)

// OrderEvent is a fact of an order.
type OrderEvent interface {
	EventName() string
}

// OrderPlaced is the fact that an order was placed.
type OrderPlaced struct{}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

// Order is the aggregate of the orders.
type Order struct{}

// Evolve applies a fact of an order.
func (*Order) Evolve(OrderEvent) {}

// Save loads the order id from orders and saves a fact under the revision
// it returned.
func Save(ctx context.Context, orders *es.Repository[*Order, OrderEvent], id string) error {
	_, revision, err := orders.Load(ctx, id)
	if err != nil {
		return err
	}

	_, err = orders.Save(ctx, revision, OrderPlaced{})

	return err
}
