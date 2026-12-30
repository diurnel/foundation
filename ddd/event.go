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
//
// A payload is plain data: its type, or the type its pointer points to,
// embeds, at any depth of embedded structs, no value of a kind that can be
// nil: an interface, a pointer, a map, a slice, a function, a channel or
// an unsafe pointer. Its EventName is then never promoted from an embedded
// value that may be nil. A named field of any kind is free. [NewEvent],
// [NewAggregateEvent] and [RestoreEvent] refuse any other payload with
// [ErrOpaquePayload].
type EventNamer interface {
	// EventName returns the name of the event the payload describes, such
	// as "ordering.OrderPlaced". It must not be empty.
	EventName() string
}

// Event is something that happened in the domain, carrying a payload of
// type P.
//
// A handler of Event[P] reads the payload with no type assertion. The
// package supplies the implementation that [NewEvent],
// [NewAggregateEvent] and [RestoreEvent] return; a store or an adapter may
// supply its own.
type Event[P any] interface {
	// ID returns the identifier of the event: a UUID version 7 in its
	// 36-character lowercase text form when NewEvent or NewAggregateEvent
	// created the event, or the ID its record gave when RestoreEvent
	// restored it.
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
	// AggregateName returns the name of the aggregate whose fact the event
	// carries, or the empty string when the event belongs to no aggregate.
	AggregateName() string
	// AggregateID returns the ID of the aggregate whose fact the event
	// carries, or the empty string when the event belongs to no aggregate.
	AggregateID() string
}

// event is the Event the package creates. Its name is the one its payload
// gives, and the aggregate it belongs to is a field of its own, never read
// from the metadata; the zero Entity stands for no aggregate, and
// [NewAggregateEvent] refuses it.
type event[P EventNamer] struct {
	id         string
	payload    P
	metadata   Metadata
	occurredAt time.Time
	aggregate  Entity
}

// NewEvent returns an event that carries payload and has the name
// payload.EventName() returns. It belongs to no aggregate, so its
// AggregateName and AggregateID are empty.
//
// The entries of every metadata value are copied into the event in the
// order given, so a later value wins over an earlier one for the same key,
// and a change made to a metadata value after the call does not reach the
// event. The package adds no entry of its own. The clock is read once: the
// same instant is the event's OccurredAt and the timestamp of its ID.
//
// NewEvent returns [ErrNilPayload] when payload is nil or is a nil pointer,
// map, slice, function or channel; [ErrOpaquePayload] when payload is not
// plain data, as [EventNamer] says; both without calling its EventName;
// and [ErrUnnamedEvent] when payload.EventName() returns the empty string.
// The event returned with an error is nil.
func NewEvent[P EventNamer](payload P, metadata ...Metadata) (Event[P], error) {
	if err := checkPayload(payload); err != nil {
		return nil, err
	}

	return newEvent(Entity{}, payload, metadata), nil
}

// NewAggregateEvent returns an event that carries payload, has the name
// payload.EventName() returns, and belongs to the aggregate that aggregate
// identifies: its AggregateName and AggregateID are the name and the ID of
// aggregate.
//
// It is what a repository calls when it saves the fact a domain method
// returned: the domain imports nothing of the foundation, so the
// repository wraps each fact into an event of its aggregate. The metadata
// and the clock are treated as [NewEvent] treats them.
//
// NewAggregateEvent checks the payload first: it returns [ErrNilPayload]
// when payload is nil or is a nil pointer, map, slice, function or
// channel; [ErrOpaquePayload] when payload is not plain data, as
// [EventNamer] says; both without calling its EventName; and
// [ErrUnnamedEvent] when payload.EventName() returns the empty string. It
// then returns
// [ErrIncompleteEvent] when aggregate has an empty ID or an empty name,
// the zero Entity among them. The event returned with an error is nil.
func NewAggregateEvent[P EventNamer](aggregate Entity, payload P, metadata ...Metadata) (Event[P], error) {
	if err := checkPayload(payload); err != nil {
		return nil, err
	}

	if aggregate.ID() == "" || aggregate.Name() == "" {
		return nil, ErrIncompleteEvent
	}

	return newEvent(aggregate, payload, metadata), nil
}

// newEvent builds the event that payload describes, which belongs to the
// aggregate identified by aggregate. The zero Entity stands for no
// aggregate. The payload has already passed [checkPayload]: each caller
// checks it once, before calling newEvent, which checks nothing. The
// metadata of the event is a new map and the given slice is only read.
func newEvent[P EventNamer](aggregate Entity, payload P, metadata []Metadata) Event[P] {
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
	}
}

// EventRecord holds what a store kept of an event besides its payload:
// everything [RestoreEvent] needs to rebuild it.
type EventRecord struct {
	// ID is the identifier the event was created with.
	ID string
	// Aggregate identifies the aggregate the event belongs to. The zero
	// Entity stands for an event that belongs to no aggregate, one
	// [NewEvent] created. An event [NewAggregateEvent] created carries a
	// complete Entity, with an ID and a name.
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
// A repository that loads an aggregate gives the payload of each restored
// event to the aggregate's own Evolve, which changes its state, never to
// [NewEvent] or [NewAggregateEvent], which would create a new event with a
// new ID and instant that the next save writes again.
//
// RestoreEvent returns [ErrNilPayload] when payload is nil or is a nil
// pointer, map, slice, function or channel; [ErrOpaquePayload] when
// payload is not plain data, as [EventNamer] says; both without calling
// its EventName; [ErrUnnamedEvent] when payload.EventName() returns the
// empty string; and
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

// checkPayload returns [ErrNilPayload] when payload is nil and
// [ErrOpaquePayload] when it is not plain data, both without calling its
// EventName, and [ErrUnnamedEvent] when its EventName is empty.
func checkPayload(payload EventNamer) error {
	if isNil(payload) {
		return ErrNilPayload
	}

	if !isPlainData(payload) {
		return ErrOpaquePayload
	}

	if payload.EventName() == "" {
		return ErrUnnamedEvent
	}

	return nil
}

// ID returns the identifier of the event.
func (e event[P]) ID() string { return e.id }

// EventName returns the name the payload gives. NewEvent,
// NewAggregateEvent and RestoreEvent refuse a payload whose name is empty,
// so it is never empty.
func (e event[P]) EventName() string { return e.payload.EventName() }

// Payload returns the payload the event was created with.
func (e event[P]) Payload() P { return e.payload }

// Metadata returns a copy of the metadata of the event, never nil.
func (e event[P]) Metadata() Metadata { return e.metadata.clone() }

// OccurredAt returns the instant the event was created.
func (e event[P]) OccurredAt() time.Time { return e.occurredAt }

// AggregateName returns the name of the aggregate the event belongs to.
func (e event[P]) AggregateName() string { return e.aggregate.Name() }

// AggregateID returns the ID of the aggregate the event belongs to.
func (e event[P]) AggregateID() string { return e.aggregate.ID() }
