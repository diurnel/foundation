package ddd

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// EventHandler handles the events of payload type P it is given.
type EventHandler[P any] interface {
	// HandleEvent handles one event. An error stops the publish that
	// delivered the event and is returned by it.
	HandleEvent(ctx context.Context, event Event[P]) error
}

// EventHandlerFunc is a function used as an [EventHandler].
type EventHandlerFunc[P any] func(ctx context.Context, event Event[P]) error

// HandleEvent calls f with the same context and event and returns its
// error unchanged.
func (f EventHandlerFunc[P]) HandleEvent(ctx context.Context, event Event[P]) error {
	return f(ctx, event)
}

// EventSubscriber is where a handler of events of payload type P is
// subscribed.
type EventSubscriber[P any] interface {
	// Subscribe subscribes handler to the events with the given names, or
	// to every event when no name is given.
	Subscribe(handler EventHandler[P], events ...string) error
}

// EventPublisher is where events of payload type P are published.
type EventPublisher[P any] interface {
	// Publish delivers the events to the handlers subscribed to them.
	Publish(ctx context.Context, events ...Event[P]) error
}

// EventDispatcher delivers the events of payload type P published on it
// to the handlers subscribed to it. It delivers inside the process,
// synchronously, in the cycle that published them: Publish returns after
// every subscribed handler has run or one has failed. It is not a message
// bus: delivery to other processes belongs to messaging, outside this
// package.
//
// There is one dispatcher per event type E, the sealed interface of the
// facts of an aggregate: the event a repository's save returned for a fact
// of the aggregate is an Event[E] and is published on an
// EventDispatcher[E], and a handler of another type does not compile as an
// argument of Subscribe.
//
// The zero EventDispatcher is usable. A dispatcher is safe for concurrent
// use and must not be copied after first use. No lock is held while a
// handler runs, so a handler may subscribe or publish on the same
// dispatcher; a handler subscribed during a publish receives only the
// events published afterwards.
//
// Subscriptions are wiring, done when the application starts. A
// subscription lasts as long as the dispatcher, and there is no way to
// cancel one.
//
// Publish stops at the first handler that returns an error, so the
// handlers before it have already run and the ones after it have not. A
// handler of a domain event therefore does only work that the transaction
// of the cycle can undo, so that a failure rolls everything back. An
// effect that cannot be undone, such as an e-mail or a message to a
// broker, is not performed by the handler: the handler records it in an
// outbox within the same transaction, and it is delivered afterwards,
// with retries. The package itself opens no transaction and keeps no
// outbox.
//
// A method called on a nil *EventDispatcher panics, as any nil pointer
// dereference does.
type EventDispatcher[P any] struct {
	mu       sync.RWMutex
	handlers subscriptions[P]
}

var _ interface {
	EventSubscriber[any]
	EventPublisher[any]
} = (*EventDispatcher[any])(nil)

// NewEventDispatcher returns a dispatcher with no handler subscribed.
func NewEventDispatcher[P any]() *EventDispatcher[P] {
	return &EventDispatcher[P]{}
}

// Subscribe subscribes handler to the events with the given names, or to
// every event when no name is given. Handlers are called in the order of
// subscription. A subscription lasts as long as the dispatcher.
//
// Subscribe returns [ErrNilHandler] and subscribes nothing when handler is
// nil or holds a nil function, pointer, map, slice or channel.
func (d *EventDispatcher[P]) Subscribe(handler EventHandler[P], events ...string) error {
	if isNil(handler) {
		return ErrNilHandler
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.handlers = d.handlers.with(newSubscription(handler, events))

	return nil
}

// Publish delivers the events in the order given and, for each event,
// calls the handlers subscribed to it in the order of subscription. The
// handlers are the ones subscribed when Publish began.
//
// Publish returns [ErrNilContext] and calls no handler when ctx is nil,
// before it looks at the events or the handlers, so also when there is no
// event or no handler. It returns [ErrNilEvent] and calls no handler when
// one of the events is nil or holds a nil pointer. The first error a
// handler returns stops the publish: no later handler is called, no later
// event is delivered, and the error is returned wrapped with the name of
// the event, so errors.Is still matches it. A context that is cancelled or
// past its deadline when a handler is about to be called stops the publish
// in the same way, and the error returned matches the context's error
// under errors.Is. Given a non-nil context, Publish returns nil when there
// is no event or no handler to call, whether or not the context is
// cancelled.
func (d *EventDispatcher[P]) Publish(ctx context.Context, events ...Event[P]) error {
	if ctx == nil {
		return ErrNilContext
	}

	if slices.ContainsFunc(events, isNilEvent[P]) {
		return ErrNilEvent
	}

	handlers := d.subscribed()

	return handlers.deliverAll(ctx, events)
}

// subscribed returns the subscriptions of the dispatcher at this instant.
// A later Subscribe never writes to the slice returned.
func (d *EventDispatcher[P]) subscribed() subscriptions[P] {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return d.handlers
}

// isNilEvent reports whether event is nil or holds a nil pointer.
func isNilEvent[P any](event Event[P]) bool {
	return isNil(event)
}

// subscriptions is the list of the handlers subscribed to a dispatcher, in
// the order of subscription. A list is never changed once built.
type subscriptions[P any] []subscription[P]

// with returns a new list holding the subscriptions of s followed by
// added. It shares no storage that s can reach.
func (s subscriptions[P]) with(added subscription[P]) subscriptions[P] {
	return append(slices.Clip(s), added)
}

// deliverAll delivers the events in the order given, stopping at the first
// error.
func (s subscriptions[P]) deliverAll(ctx context.Context, events []Event[P]) error {
	var err error
	for i := 0; i < len(events) && err == nil; i++ {
		err = s.deliver(ctx, events[i])
	}

	return err
}

// deliver gives event to each subscription in the order of subscription,
// stopping at the first error.
func (s subscriptions[P]) deliver(ctx context.Context, event Event[P]) error {
	var err error
	for i := 0; i < len(s) && err == nil; i++ {
		err = s[i].deliver(ctx, event)
	}

	return err
}

// subscription is one handler and the names of the events it was
// subscribed to. No names means every event.
type subscription[P any] struct {
	handler EventHandler[P]
	names   map[string]struct{}
}

// newSubscription returns the subscription of handler to the events with
// the given names. The names are copied.
func newSubscription[P any](handler EventHandler[P], names []string) subscription[P] {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}

	return subscription[P]{handler: handler, names: set}
}

// wants reports whether the subscription covers the event with the given
// name.
func (s subscription[P]) wants(name string) bool {
	if len(s.names) == 0 {
		return true
	}

	_, named := s.names[name]

	return named
}

// deliver calls the handler with event when the subscription covers it
// and ctx is neither cancelled nor past its deadline. The error of ctx, or
// an error of the handler, is returned wrapped with the name of the event.
func (s subscription[P]) deliver(ctx context.Context, event Event[P]) error {
	if !s.wants(event.EventName()) {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("ddd: publishing %q: %w", event.EventName(), err)
	}

	if err := s.handler.HandleEvent(ctx, event); err != nil {
		return fmt.Errorf("ddd: handling %q: %w", event.EventName(), err)
	}

	return nil
}
