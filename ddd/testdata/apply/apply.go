// Package apply builds the table of state changes of an aggregate from
// method expressions, with no explicit type argument. It must build.
package apply

import "github.com/diurnel/foundation/ddd"

// InvoiceIssued is the payload of an invoice that was issued.
type InvoiceIssued struct {
	Total int
}

// EventName returns the name of the event.
func (InvoiceIssued) EventName() string { return "billing.InvoiceIssued" }

// invoice is an aggregate whose state change is an unexported method.
type invoice struct {
	total int
}

// issued applies an InvoiceIssued.
func (i *invoice) issued(payload InvoiceIssued) {
	i.total = payload.Total
}

// stateChanges is the table of an invoice. Both type arguments of Apply are
// inferred from the method expression; only the event type of the table is
// written.
var stateChanges = ddd.NewStateChanges[InvoiceIssued](ddd.Apply((*invoice).issued))

// Issue applies an InvoiceIssued to a new invoice and returns its total.
func Issue(total int) (int, error) {
	event, err := ddd.NewEvent(InvoiceIssued{Total: total})
	if err != nil {
		return 0, err
	}

	i := &invoice{}
	err = stateChanges.Apply(i, event)

	return i.total, err
}
