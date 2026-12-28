package ddd

import (
	"maps"
	"time"
)

// EventNamer is what a payload must be to become an event: it gives the
// name of the event it describes.
//
// The name belongs to the payload type, so an event cannot be created with
// a payload and the name of another one.
type EventNamer interface {
	// EventName returns the name of the event the payload describes, such
	// as "ordering.OrderPlaced". It must not be empty.
	EventName() string
}

// Event is something that happened in the domain, carrying a payload of
// type P.
//
// A handler of Event[P] reads the payload with no type assertion. The
// package supplies the implementation that [NewEvent] and
// [Aggregate.Record] return; a store or an adapter may supply its own.
type Event[P any] interface {
	// ID returns the identifier of the event, a UUID version 7 in its
	// 36-character lowercase text form.
	ID() string
	// EventName returns the name of the event, the one its payload gave
	// when the event was created.
	EventName() string
	// Payload returns the payload the event was created with.
	Payload() P
	// Metadata returns a copy of the metadata of the event, never nil.
	// Changing the copy does not change the event.
	Metadata() Metadata
	// OccurredAt returns the instant the event was created.
	OccurredAt() time.Time
	// AggregateName returns the name of the aggregate that recorded the
	// event, or the empty string when no aggregate did.
	AggregateName() string
	// AggregateID returns the ID of the aggregate that recorded the event,
	// or the empty string when no aggregate did.
	AggregateID() string
}

// event is the Event the package creates. The name and the ID of the
// aggregate are fields of their own and are never read from the metadata.
type event[P any] struct {
	id            string
	name          string
	payload       P
	metadata      Metadata
	occurredAt    time.Time
	aggregateName string
	aggregateID   string
}

// NewEvent returns an event that carries payload and has the name
// payload.EventName() returns. No aggregate recorded it, so its
// AggregateName and AggregateID are empty.
//
// The entries of every metadata value are copied into the event in the
// order given, so a later value wins over an earlier one for the same key,
// and a change made to a metadata value after the call does not reach the
// event. The package adds no entry of its own. The clock is read once: the
// same instant is the event's OccurredAt and the timestamp of its ID.
//
// NewEvent returns [ErrNilPayload] when payload is nil or is a nil pointer,
// map, slice, function or channel, without calling its EventName, and [ErrUnnamedEvent] when
// payload.EventName() returns the empty string. The event returned with an
// error is nil.
func NewEvent[P EventNamer](payload P, metadata ...Metadata) (Event[P], error) {
	return newEvent(Entity{}, payload, metadata)
}

// newEvent builds the event that payload describes, recorded by the
// aggregate identified by aggregate. The zero Entity stands for no
// aggregate. The metadata of the event is a new map and the given slice is
// only read.
func newEvent[P EventNamer](aggregate Entity, payload P, metadata []Metadata) (Event[P], error) {
	if isNil(payload) {
		return nil, ErrNilPayload
	}

	name := payload.EventName()
	if name == "" {
		return nil, ErrUnnamedEvent
	}

	now := time.Now()

	merged := make(Metadata)
	for _, m := range metadata {
		maps.Copy(merged, m)
	}

	return event[P]{
		id:            newID(now),
		name:          name,
		payload:       payload,
		metadata:      merged,
		occurredAt:    now,
		aggregateName: aggregate.Name(),
		aggregateID:   aggregate.ID(),
	}, nil
}

// ID returns the identifier of the event.
func (e event[P]) ID() string { return e.id }

// EventName returns the name the payload gave when the event was created.
func (e event[P]) EventName() string { return e.name }

// Payload returns the payload the event was created with.
func (e event[P]) Payload() P { return e.payload }

// Metadata returns a copy of the metadata of the event, never nil.
func (e event[P]) Metadata() Metadata { return e.metadata.clone() }

// OccurredAt returns the instant the event was created.
func (e event[P]) OccurredAt() time.Time { return e.occurredAt }

// AggregateName returns the name of the aggregate that recorded the event.
func (e event[P]) AggregateName() string { return e.aggregateName }

// AggregateID returns the ID of the aggregate that recorded the event.
func (e event[P]) AggregateID() string { return e.aggregateID }
