package ddd

import "context"

// Handler is the one shape of the handlers of slices and views: it takes a
// command or a query of type C and returns a result of type R. Because
// every handler has this shape, one helper per transport serves them all.
type Handler[C, R any] interface {
	// Handle handles command and returns its result, or the error that
	// kept it from having one.
	Handle(ctx context.Context, command C) (R, error)
}

// HandlerFunc is a function used as a [Handler], the one shape of the
// handlers of slices and views.
type HandlerFunc[C, R any] func(ctx context.Context, command C) (R, error)

// Handle calls f with the same context and command and returns its result
// and error unchanged.
func (f HandlerFunc[C, R]) Handle(ctx context.Context, command C) (R, error) {
	return f(ctx, command)
}
