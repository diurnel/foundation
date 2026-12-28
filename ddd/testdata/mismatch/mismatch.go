// Package mismatch subscribes a handler of another payload type than the
// one of its dispatcher. It must not build.
package mismatch

import (
	"context"

	"github.com/diurnel/foundation/ddd"
)

// Subscribe subscribes a handler of Event[int] to a dispatcher of payload
// type string, which the compiler refuses.
func Subscribe() error {
	dispatcher := ddd.NewEventDispatcher[string]()
	handler := ddd.EventHandlerFunc[int](func(context.Context, ddd.Event[int]) error {
		return nil
	})

	return dispatcher.Subscribe(handler)
}
