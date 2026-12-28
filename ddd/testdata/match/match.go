// Package match subscribes a handler of the payload type of its
// dispatcher. It must build.
package match

import (
	"context"

	"github.com/diurnel/foundation/ddd"
)

// Subscribe subscribes a handler of Event[string] to a dispatcher of
// payload type string.
func Subscribe() error {
	dispatcher := ddd.NewEventDispatcher[string]()
	handler := ddd.EventHandlerFunc[string](func(context.Context, ddd.Event[string]) error {
		return nil
	})

	return dispatcher.Subscribe(handler)
}
