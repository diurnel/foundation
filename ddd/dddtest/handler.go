// Package dddtest provides hand-written fakes for tests of code that uses
// package ddd.
//
// [Handler] is an event handler that records the events it is given, for a
// test that subscribes it to a dispatcher and then reads what was
// delivered.
package dddtest

import (
	"context"
	"slices"
	"sync"

	"github.com/diurnel/foundation/ddd"
)

// Handler is an event handler that records every event it is given and
// returns the error it was configured with.
//
// The zero Handler is ready to use and returns nil. A Handler is safe for
// concurrent use, apart from the field Err, and must not be copied after
// first use.
type Handler[P any] struct {
	// Err is returned by every call to HandleEvent. Set it before the
	// handler is used; it is read without synchronization.
	Err error

	mu     sync.Mutex
	events received[P]
}

var _ ddd.EventHandler[any] = (*Handler[any])(nil)

// HandleEvent records event and returns Err. The event is recorded
// whatever Err is.
func (h *Handler[P]) HandleEvent(_ context.Context, event ddd.Event[P]) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.events.add(event)

	return h.Err
}

// Events returns a copy of the events recorded so far, in the order
// received. Changing the returned slice does not change the handler.
func (h *Handler[P]) Events() []ddd.Event[P] {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.events.snapshot()
}

// received is the list of the events a handler was given, in the order
// received.
type received[P any] []ddd.Event[P]

// add puts event at the end of the list.
func (r *received[P]) add(event ddd.Event[P]) {
	*r = append(*r, event)
}

// snapshot returns a copy of the list that shares no storage with it.
func (r *received[P]) snapshot() []ddd.Event[P] {
	return slices.Clone(*r)
}
