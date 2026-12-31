// Package foreignrevision saves a fact of an order under the revision that
// the repository of invoices returned. It must not build.
package foreignrevision

import (
	"context"

	"github.com/diurnel/foundation/es"
)

// OrderEvent is a fact of an order.
type OrderEvent interface {
	EventName() string
	order()
}

// OrderPlaced is the fact that an order was placed.
type OrderPlaced struct{}

// EventName returns the name of the event.
func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }

func (OrderPlaced) order() {}

// Order is the aggregate of the orders.
type Order struct{}

// Evolve applies a fact of an order.
func (*Order) Evolve(OrderEvent) {}

// InvoiceEvent is a fact of an invoice.
type InvoiceEvent interface {
	EventName() string
	invoice()
}

// Invoice is the aggregate of the invoices.
type Invoice struct{}

// Evolve applies a fact of an invoice.
func (*Invoice) Evolve(InvoiceEvent) {}

// Save loads the invoice id from invoices and saves a fact of an order
// under the revision it returned, which the compiler refuses.
func Save(ctx context.Context, orders *es.Repository[*Order, OrderEvent], invoices *es.Repository[*Invoice, InvoiceEvent], id string) error {
	_, revision, err := invoices.Load(ctx, id)
	if err != nil {
		return err
	}

	_, err = orders.Save(ctx, revision, OrderPlaced{})

	return err
}
