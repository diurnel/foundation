package ddd

import (
	"maps"
	"time"
)

// EventNamer is what a payload must be to become an event: it gives the
// name of the event it describes.
//
// The name belongs to the payload type, so an event cannot be created with
// a payload and the name of another one. An event reads the name from its
// payload on every call, so EventName returns the same name on every call:
// a constant of the payload type.
type EventNamer interface {
	// EventName returns the name of the event the payload describes, such
	// as "ordering.OrderPlaced". It must not be empty.
	EventName() string
}

// Event is something that happened in the domain, carrying a payload of
// type P.
//
// A handler of Event[P] reads the payload with no type assertion. The
// package supplies the implementation that [NewEvent], [Aggregate.Record]
// and [RestoreEvent] return; a store or an adapter may supply its own.
type Event[P any] interface {
	// ID returns the identifier of the event: a UUID version 7 in its
	// 36-character lowercase text form when NewEvent or Record created the
	// event, or the ID its record gave when RestoreEvent restored it.
	ID() string
	// EventName returns the name of the event, the one its payload gives.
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

// event is the Event the package creates. Its name is the one its payload
// gives, and the aggregate that recorded it is a field of its own, never
// read from the metadata; the zero Entity stands for no aggregate.
type event[P EventNamer] struct {
	id         string
	payload    P
	metadata   Metadata
	occurredAt time.Time
	aggregate  Entity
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
// map, slice, function or channel, without calling its EventName, and
// [ErrUnnamedEvent] when payload.EventName() returns the empty string. The
// event returned with an error is nil.
func NewEvent[P EventNamer](payload P, metadata ...Metadata) (Event[P], error) {
	return newEvent(Entity{}, payload, metadata)
}

// newEvent builds the event that payload describes, recorded by the
// aggregate identified by aggregate. The zero Entity stands for no
// aggregate. The metadata of the event is a new map and the given slice is
// only read.
func newEvent[P EventNamer](aggregate Entity, payload P, metadata []Metadata) (Event[P], error) {
	if err := checkPayload(payload); err != nil {
		return nil, err
	}

	now := time.Now()

	merged := make(Metadata)
	for _, m := range metadata {
		maps.Copy(merged, m)
	}

	return event[P]{
		id:         newID(now),
		payload:    payload,
		metadata:   merged,
		occurredAt: now,
		aggregate:  aggregate,
	}, nil
}

// EventRecord holds what a store kept of an event besides its payload:
// everything [RestoreEvent] needs to rebuild it.
type EventRecord struct {
	// ID is the identifier the event was created with.
	ID string
	// Aggregate identifies the aggregate that recorded the event. The zero
	// Entity stands for an event no aggregate recorded, one [NewEvent]
	// created.
	Aggregate Entity
	// Metadata is the metadata of the event. Nil stands for none.
	Metadata Metadata
	// OccurredAt is the instant the event was created.
	OccurredAt time.Time
}

// RestoreEvent rebuilds an event created before from its payload and what
// a store kept of it. The event returned has the ID, the aggregate, the
// metadata and the instant of record, and the name payload.EventName()
// returns.
//
// RestoreEvent creates no ID and reads no clock. It does not check that
// the ID is a UUID version 7, since a store may hold events whose IDs were
// created elsewhere. The metadata of record is copied into the event, so a
// later change to record.Metadata does not reach it.
//
// A repository that loads an aggregate gives each restored event to the
// aggregate's ApplyEvent, never to [Aggregate.Record], which would record
// a new event that the next save writes again.
//
// RestoreEvent returns [ErrNilPayload] when payload is nil or is a nil
// pointer, map, slice, function or channel, without calling its EventName;
// [ErrUnnamedEvent] when payload.EventName() returns the empty string; and
// [ErrIncompleteEvent] when record has an empty ID or a zero OccurredAt.
// The event returned with an error is nil.
func RestoreEvent[P EventNamer](payload P, record EventRecord) (Event[P], error) {
	if err := checkPayload(payload); err != nil {
		return nil, err
	}

	if record.ID == "" || record.OccurredAt.IsZero() {
		return nil, ErrIncompleteEvent
	}

	return event[P]{
		id:         record.ID,
		payload:    payload,
		metadata:   record.Metadata.clone(),
		occurredAt: record.OccurredAt,
		aggregate:  record.Aggregate,
	}, nil
}

// checkPayload returns [ErrNilPayload] when payload is nil, without calling
// its EventName, and [ErrUnnamedEvent] when its EventName is empty.
func checkPayload(payload EventNamer) error {
	if isNil(payload) {
		return ErrNilPayload
	}

	if payload.EventName() == "" {
		return ErrUnnamedEvent
	}

	return nil
}

// ID returns the identifier of the event.
func (e event[P]) ID() string { return e.id }

// EventName returns the name the payload gives. NewEvent, Record and
// RestoreEvent refuse a payload whose name is empty, so it is never empty.
func (e event[P]) EventName() string { return e.payload.EventName() }

// Payload returns the payload the event was created with.
func (e event[P]) Payload() P { return e.payload }

// Metadata returns a copy of the metadata of the event, never nil.
func (e event[P]) Metadata() Metadata { return e.metadata.clone() }

// OccurredAt returns the instant the event was created.
func (e event[P]) OccurredAt() time.Time { return e.occurredAt }

// AggregateName returns the name of the aggregate that recorded the event.
func (e event[P]) AggregateName() string { return e.aggregate.Name() }

// AggregateID returns the ID of the aggregate that recorded the event.
func (e event[P]) AggregateID() string { return e.aggregate.ID() }
