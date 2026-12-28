// Package applyunnamed builds an entry of a table of state changes from a
// method whose payload type has no EventName method. It must not build.
package applyunnamed

import "github.com/diurnel/foundation/ddd"

// InvoiceIssued is a payload that does not name its event.
type InvoiceIssued struct {
	Total int
}

// invoice is an aggregate whose state change takes a payload with no name.
type invoice struct {
	total int
}

// issued applies an InvoiceIssued.
func (i *invoice) issued(payload InvoiceIssued) {
	i.total = payload.Total
}

// Entry returns the entry of issued, which the compiler refuses.
func Entry() ddd.StateChange[*invoice] {
	return ddd.Apply((*invoice).issued)
}
