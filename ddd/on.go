package ddd

import (
	"context"
	"reflect"
	"time"
)

// On subscribes handle to the events published on d whose payload has
// type P, and gives it each of them as an Event[P], so that the handler of
// an aggregate with several payload types needs no type switch. Both type
// arguments are inferred from d and from handle.
//
// An event is chosen by the type of its payload, never by its name. On
// accepts a P that can be assigned to E: a type of payload of E, or an
// interface whose every value is an E, which is E itself or an interface
// that embeds E and adds methods. The handler receives every event whose
// payload has type P or implements P; an event with another payload is
// not given to it and is no error. Every other P is refused with
// [ErrForeignEvent]: a type that is not a payload of E, and an interface
// not every value of which is an E, such as any, an interface with fewer
// methods than E or one E does not implement. A handler of every event of
// d takes E as P, or is given to [EventDispatcher.Subscribe].
//
// The check runs when On is called, not at compile time, because Go has
// no constraint that says a type parameter P can be assigned to E.
//
// The event the handler receives carries the payload as a P and has the
// ID, the name, the metadata, the instant and the aggregate of the
// published event.
//
// On subscribes through [EventDispatcher.Subscribe] with no event names,
// so the order of delivery, the wrapping of the errors that handle returns and
// the check of the context are those of Subscribe and of
// [EventDispatcher.Publish]. The subscription counts as a handler of every
// event: Publish checks the context before it for each event, so a
// cancelled context stops a publish there even when the payload of the
// event is not a P and handle would not have been called. The subscription
// lasts as long as the dispatcher.
//
// On returns [ErrNilHandler] when handle is nil, and otherwise
// [ErrForeignEvent] when a P cannot be assigned to E, so a nil handle of a
// refused P reports ErrNilHandler. In both cases nothing is subscribed.
//
// A nil d panics in Subscribe, as a method called on a nil
// *EventDispatcher does. The two errors above are returned before d is
// used.
func On[E, P any](d *EventDispatcher[E], handle func(context.Context, Event[P]) error) error {
	if handle == nil {
		return ErrNilHandler
	}

	if !reflect.TypeFor[P]().AssignableTo(reflect.TypeFor[E]()) {
		return ErrForeignEvent
	}

	return d.Subscribe(payloadHandler[E, P](handle))
}

// payloadHandler is a function of the events of payload type P used as a
// handler of the events of payload type E. It is what On subscribes.
type payloadHandler[E, P any] func(context.Context, Event[P]) error

// HandleEvent calls h with a view of published when its payload is a P,
// and returns the error of h unchanged. It does nothing and returns nil
// when the payload has another type.
func (h payloadHandler[E, P]) HandleEvent(ctx context.Context, published Event[E]) error {
	payload, ok := any(published.Payload()).(P)
	if !ok {
		return nil
	}

	return h(ctx, payloadEvent[E, P]{published: published, payload: payload})
}

// payloadEvent is a published event of payload type E seen as an event of
// payload type P: it holds the payload already asserted and takes
// everything else from the published event.
type payloadEvent[E, P any] struct {
	published Event[E]
	payload   P
}

// ID returns the identifier of the published event.
func (e payloadEvent[E, P]) ID() string { return e.published.ID() }

// EventName returns the name of the published event.
func (e payloadEvent[E, P]) EventName() string { return e.published.EventName() }

// Payload returns the payload of the published event, as a P.
func (e payloadEvent[E, P]) Payload() P { return e.payload }

// Metadata returns the metadata of the published event.
func (e payloadEvent[E, P]) Metadata() Metadata { return e.published.Metadata() }

// OccurredAt returns the instant the published event was created.
func (e payloadEvent[E, P]) OccurredAt() time.Time { return e.published.OccurredAt() }

// AggregateName returns the name of the aggregate the published event
// belongs to.
func (e payloadEvent[E, P]) AggregateName() string { return e.published.AggregateName() }

// AggregateID returns the ID of the aggregate the published event belongs
// to.
func (e payloadEvent[E, P]) AggregateID() string { return e.published.AggregateID() }
