package ddd

import "fmt"

// StateChange is one entry of a [StateChanges] table: the change of the
// state of an aggregate of type A by the events of one payload type. It is
// built with [Apply].
//
// The zero StateChange holds no change: a table that holds it returns
// [ErrNilStateChange] for every non-nil payload; a nil payload gets
// [ErrNilPayload] first.
type StateChange[A any] struct {
	change change[A]
}

// Apply returns the entry of a table that gives apply every payload of
// type P. Both type arguments are inferred from a method expression of the
// aggregate, so an entry is written with no type argument:
//
//	ddd.Apply((*invoice).issued)
//
// The state change is an unexported method of the aggregate that changes
// its state from one payload and does nothing else: it validates nothing
// and returns nothing, because the domain method that recorded the event
// already decided.
//
// When P is an interface, the entry accepts every payload that implements
// it. A payload type with no EventName method fails to compile as P.
func Apply[A any, P EventNamer](apply func(A, P)) StateChange[A] {
	if apply == nil {
		return StateChange[A]{}
	}

	return StateChange[A]{change: payloadChange[A, P](apply)}
}

// accepts reports whether the entry holds a change for payload. It applies
// nothing.
func (s StateChange[A]) accepts(payload EventNamer) bool {
	return s.change.accepts(payload)
}

// apply gives aggregate and payload to the change of the entry.
func (s StateChange[A]) apply(aggregate A, payload EventNamer) {
	s.change.apply(aggregate, payload)
}

// valid reports whether the entry holds a change.
func (s StateChange[A]) valid() bool {
	return s.change != nil
}

// StateChanges is the table through which an aggregate of type A changes
// its state from the events of event type E: one entry for each payload
// type, each holding an unexported method of the aggregate. The ApplyEvent
// method of the aggregate delegates to the Apply method of the table, so
// no method of the aggregate holds a type switch over its payloads:
//
//	var invoiceStateChanges = ddd.NewStateChanges[InvoiceEvent](
//		ddd.Apply((*invoice).issued),
//		ddd.Apply((*invoice).paid),
//	)
//
//	func (i *invoice) ApplyEvent(event ddd.Event[InvoiceEvent]) error {
//		return invoiceStateChanges.Apply(i, event)
//	}
//
// The type argument E is written once, at the declaration, and A is
// inferred from the entries. E makes an event of another event type, such
// as an event of another aggregate, fail to compile as the argument of
// Apply. An entry of a concrete payload type that does not implement E
// compiles, but never matches an event of the table, while an entry of an
// interface type matches every payload that implements that interface.
//
// A table applies facts that a domain method already decided, and decides
// nothing itself. It is not the State pattern: no state object is swapped,
// and what a command may do is decided in the domain method.
//
// The zero StateChanges has no entry, so its Apply returns
// [ErrUnappliedEvent] for every payload. A StateChanges is never changed
// once built and is safe for concurrent use; it is meant to be declared
// once, in a package-level variable.
type StateChanges[E EventNamer, A any] struct {
	entries stateEntries[A]
}

// NewStateChanges returns the table of the events of event type E that
// holds the given entries. E is given explicitly and A is inferred from
// the entries. The entries are copied, so a later change to the slice
// given does not reach the table.
//
// One event never represents two facts relevant to the business, so each
// payload type has exactly one state change in the table. A table in which
// two entries accept one payload refuses that payload with
// [ErrAmbiguousStateChange].
func NewStateChanges[E EventNamer, A any](changes ...StateChange[A]) StateChanges[E, A] {
	return StateChanges[E, A]{entries: stateEntries[A](changes).clone()}
}

// Apply gives aggregate and the payload of event to the one state change
// of the table that accepts that payload, and returns nil.
//
// Apply returns [ErrNilPayload] when event is nil or holds a nil pointer,
// and when its payload is nil or is a nil pointer, map, slice, function or
// channel, without calling the EventName of the payload. For every
// non-nil payload, it returns [ErrNilStateChange] when an entry of the
// table was built with a nil function. It returns [ErrUnappliedEvent] when
// no entry accepts the payload and [ErrAmbiguousStateChange] when more
// than one does, both wrapped with the name of the event. When it returns
// an error, no state change was applied.
//
// Apply does not look at aggregate: a nil aggregate is passed on to the
// state change as it is.
func (t StateChanges[E, A]) Apply(aggregate A, event Event[E]) error {
	if isNil(event) {
		return ErrNilPayload
	}

	payload := event.Payload()
	if isNil(payload) {
		return ErrNilPayload
	}

	if !t.entries.valid() {
		return ErrNilStateChange
	}

	return t.entries.applyOne(aggregate, payload)
}

// stateEntries is the list of the entries of a table, in the order given.
type stateEntries[A any] []StateChange[A]

// clone returns a copy of the list that shares no storage with it.
func (l stateEntries[A]) clone() stateEntries[A] {
	return append(stateEntries[A](nil), l...)
}

// valid reports whether every entry of the list holds a change.
func (l stateEntries[A]) valid() bool {
	valid := true
	for i := 0; i < len(l) && valid; i++ {
		valid = l[i].valid()
	}

	return valid
}

// applyOne gives aggregate and payload to the change of the one entry of
// the list that accepts payload. It returns [ErrUnappliedEvent] when no
// entry accepts payload and [ErrAmbiguousStateChange] when more than one
// does, each wrapped with the name of the event, and applies nothing then.
func (l stateEntries[A]) applyOne(aggregate A, payload EventNamer) error {
	selected := selection[A]{payload: payload}
	for _, entry := range l {
		selected = selected.with(entry)
	}

	return selected.applyTo(aggregate)
}

// selection is the state of one scan of a table for payload: how many
// entries accepted the payload so far, and the last of them. It applies
// nothing until applyTo is called.
type selection[A any] struct {
	payload EventNamer
	count   int
	entry   StateChange[A]
}

// with returns the selection that follows s once entry is scanned: s
// unchanged when entry does not accept the payload, and otherwise one more
// accepting entry, entry being the last.
func (s selection[A]) with(entry StateChange[A]) selection[A] {
	if !entry.accepts(s.payload) {
		return s
	}

	return selection[A]{payload: s.payload, count: s.count + 1, entry: entry}
}

// applyTo gives aggregate and the payload to the change of the one entry
// that accepted the payload. It returns [ErrUnappliedEvent] when no entry
// accepted it and [ErrAmbiguousStateChange] when more than one did, each
// wrapped with the name of the event, and applies nothing then.
func (s selection[A]) applyTo(aggregate A) error {
	switch s.count {
	case 0:
		return fmt.Errorf("%w: %s", ErrUnappliedEvent, s.payload.EventName())
	case 1:
		s.entry.apply(aggregate, s.payload)

		return nil
	default:
		return fmt.Errorf("%w: %s", ErrAmbiguousStateChange, s.payload.EventName())
	}
}

// change is what an entry holds: a test of the payloads it accepts, kept
// apart from the application of the change so that a table can count the
// entries that accept a payload without applying any.
type change[A any] interface {
	accepts(payload EventNamer) bool
	apply(aggregate A, payload EventNamer)
}

// payloadChange is a function of the payloads of type P used as the
// change of an entry of a table of aggregates of type A.
type payloadChange[A any, P EventNamer] func(A, P)

// accepts reports whether payload is a P.
func (c payloadChange[A, P]) accepts(payload EventNamer) bool {
	_, ok := payload.(P)

	return ok
}

// apply calls c with aggregate and payload when payload is a P, and does
// nothing otherwise.
func (c payloadChange[A, P]) apply(aggregate A, payload EventNamer) {
	if typed, ok := payload.(P); ok {
		c(aggregate, typed)
	}
}
