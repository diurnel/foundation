// Package applyforeign gives Apply of the table of state changes of one
// aggregate an event of the event type of another aggregate. It must not
// build.
package applyforeign

import "github.com/diurnel/foundation/ddd"

// InvoiceEvent is what an invoice records.
type InvoiceEvent interface {
	ddd.EventNamer
	// invoiceEvent marks a payload as an event of the invoice.
	invoiceEvent()
}

// OrderEvent is what an order records.
type OrderEvent interface {
	ddd.EventNamer
	// orderEvent marks a payload as an event of the order.
	orderEvent()
}

// InvoiceIssued is an event payload of an invoice.
type InvoiceIssued struct {
	Total int
}

// EventName returns the name of the event.
func (InvoiceIssued) EventName() string { return "billing.InvoiceIssued" }

func (InvoiceIssued) invoiceEvent() {}

// invoice is an aggregate whose state change is an unexported method.
type invoice struct {
	total int
}

// issued applies an InvoiceIssued.
func (i *invoice) issued(payload InvoiceIssued) {
	i.total = payload.Total
}

// invoiceStateChanges is the table of an invoice, declared with its event
// type.
var invoiceStateChanges = ddd.NewStateChanges[InvoiceEvent](ddd.Apply((*invoice).issued))

// Apply gives the table of an invoice an event of an order, which the
// compiler refuses.
func Apply(event ddd.Event[OrderEvent]) error {
	return invoiceStateChanges.Apply(&invoice{}, event)
}
