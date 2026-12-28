package ddd

import (
	"fmt"
	"slices"
)

// Aggregate is what a product embeds to become an aggregate root: it keeps
// the identity of the aggregate and the events recorded since the last
// commit.
//
// E is the type of the payloads the aggregate records. It is usually a
// sealed interface of the product, one that embeds [EventNamer] and adds
// an unexported method that only the event payloads of the aggregate
// declare, so that a payload of another aggregate does not compile as an
// argument of Record.
//
// The struct of the product implements [EventApplier] and is the one
// given to Record, so that every event recorded is applied first.
//
// A product embeds an Aggregate by value in its own struct and uses that
// struct through a pointer. The ID and the name are fixed by [NewAggregate]
// and cannot be changed afterwards. The zero Aggregate is usable and has an
// empty ID and an empty name.
//
// An Aggregate must not be copied after first use: a copy would share the
// recorded events with the original. It is not safe for concurrent use.
//
// A method called on a nil *Aggregate panics, as any nil pointer
// dereference does.
type Aggregate[E EventNamer] struct {
	entity Entity
	events uncommittedEvents[E]
}

// NewAggregate returns an aggregate with the given ID and name and no
// uncommitted event.
func NewAggregate[E EventNamer](id, name string) Aggregate[E] {
	return Aggregate[E]{entity: NewEntity(id, name)}
}

// ID returns the ID the aggregate was created with.
func (a *Aggregate[E]) ID() string { return a.entity.ID() }

// Name returns the name the aggregate was created with.
func (a *Aggregate[E]) Name() string { return a.entity.Name() }

// Equals reports whether other has the same ID as the aggregate.
//
// Equals returns false when other is nil or holds a nil pointer.
func (a *Aggregate[E]) Equals(other IDer) bool { return a.entity.Equals(other) }

// EventApplier is what changes the state of an aggregate from the events
// of payload type E. The aggregate implements it: its ApplyEvent delegates
// to a [StateChanges] table, so that no method of the aggregate holds a
// type switch over its payloads:
//
//	func (i *invoice) ApplyEvent(event ddd.Event[InvoiceEvent]) error {
//		return invoiceStateChanges.Apply(i, event)
//	}
//
// [Aggregate.Record] calls ApplyEvent for each event it records, and the
// package that loads an aggregate from its events calls ApplyEvent for
// each of them, in order.
type EventApplier[E EventNamer] interface {
	ApplyEvent(event Event[E]) error
}

// Record creates the event that payload describes, gives it to the
// ApplyEvent of to, keeps it among the uncommitted events of the aggregate
// and returns it. The name of the event is the one payload.EventName()
// returns, and the event carries the name and the ID of the aggregate in
// AggregateName and AggregateID. Nothing is delivered: the event stays in
// the aggregate until [Aggregate.CommitEvents] is called.
//
// The [EventApplier] is the aggregate itself. A domain method validates,
// records and returns what Record returned, for its caller to publish once the
// aggregate is saved; it assigns no field, because the state changes in
// ApplyEvent:
//
//	func (i *invoice) pay() (ddd.Event[InvoiceEvent], error) {
//		return i.Record(i, invoicePaid{})
//	}
//
// Record calls ApplyEvent once, before the event is among the uncommitted
// events, so the state ApplyEvent changed is visible when Record returns.
// The event is kept only when ApplyEvent returns nil: an aggregate keeps no
// event it did not apply and applies no event it does not keep.
//
// The entries of every metadata value are copied into the event in the
// order given, so a later value wins over an earlier one for the same key.
// Record adds no entry of its own, and changes neither the metadata values
// nor the slice that holds them.
//
// Record returns [ErrNilPayload] when payload is nil or is a nil pointer,
// map, slice, function or channel, and [ErrUnnamedEvent] when
// payload.EventName() returns the empty string. It returns an error that
// matches [ErrNilApplier] when to is nil or holds a nil pointer, and an
// error that matches the one ApplyEvent returned when ApplyEvent fails. In
// every such case nothing is recorded and the event returned is nil.
func (a *Aggregate[E]) Record(to EventApplier[E], payload E, metadata ...Metadata) (Event[E], error) {
	recorded, err := newEvent(a.entity, payload, metadata)
	if err != nil {
		return nil, err
	}

	if isNil(to) {
		return nil, fmt.Errorf("%w: %s", ErrNilApplier, recorded.EventName())
	}

	if err := to.ApplyEvent(recorded); err != nil {
		return nil, fmt.Errorf("ddd: apply %s: %w", recorded.EventName(), err)
	}

	a.events.add(recorded)

	return recorded, nil
}

// UncommittedEvents returns a copy of the events recorded since the last
// call to [Aggregate.CommitEvents], in the order of recording. Changing
// the returned slice does not change the aggregate.
//
// UncommittedEvents and CommitEvents are for the code that saves an
// aggregate and publishes on its behalf, outside this package. A command
// handler calls neither: it publishes the event the domain method returned.
//
// The slice is what Publish of an [EventDispatcher] of E takes:
// dispatcher.Publish(ctx, aggregate.UncommittedEvents()...).
func (a *Aggregate[E]) UncommittedEvents() []Event[E] {
	return a.events.snapshot()
}

// CommitEvents forgets the uncommitted events, once they were saved.
func (a *Aggregate[E]) CommitEvents() {
	a.events.clear()
}

// uncommittedEvents is the list of the events an aggregate recorded and
// did not commit yet, in the order of recording.
type uncommittedEvents[E EventNamer] []Event[E]

// add puts event at the end of the list.
func (u *uncommittedEvents[E]) add(event Event[E]) {
	*u = append(*u, event)
}

// snapshot returns a copy of the list that shares no storage with it.
func (u *uncommittedEvents[E]) snapshot() []Event[E] {
	return slices.Clone(*u)
}

// clear empties the list and releases its storage.
func (u *uncommittedEvents[E]) clear() {
	*u = nil
}
