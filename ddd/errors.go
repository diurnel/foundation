package ddd

import "errors"

var (
	// ErrNilHandler reports a nil handler given to Subscribe or to On: a
	// nil interface, an interface that holds a nil function, pointer, map,
	// slice or channel, or a nil function. Nothing was subscribed.
	ErrNilHandler = errors.New("ddd: handler is nil")

	// ErrForeignEvent reports a handler given to On whose payload type
	// cannot be assigned to the payload type of the dispatcher, so that no
	// event published on it could carry such a payload. Nothing was
	// subscribed.
	ErrForeignEvent = errors.New("ddd: event is foreign to the dispatcher")

	// ErrNilEvent reports a nil event among the events given to Publish: a
	// nil interface, or an interface that holds a nil pointer. No handler
	// was called, not even for the events that came before it.
	ErrNilEvent = errors.New("ddd: event is nil")

	// ErrNilContext reports a nil context given to Publish. No handler was
	// called, and the events were not looked at.
	ErrNilContext = errors.New("ddd: context is nil")

	// ErrNilPayload reports a nil payload given to NewEvent, to
	// RestoreEvent, to Record or to Apply of a [StateChanges] table: a nil
	// interface, or a nil pointer, function, map, slice or channel held as
	// the payload. Apply also returns it for a nil event, or a nil pointer
	// held as the event. No event was created, nothing was recorded and no
	// state change was applied.
	ErrNilPayload = errors.New("ddd: payload is nil")

	// ErrUnnamedEvent reports a payload given to NewEvent, to RestoreEvent
	// or to Record whose EventName returns the empty string. No event was
	// created and nothing was recorded.
	ErrUnnamedEvent = errors.New("ddd: event has no name")

	// ErrIncompleteEvent reports an [EventRecord] given to RestoreEvent
	// whose ID is empty or whose OccurredAt is the zero time. No event was
	// restored.
	ErrIncompleteEvent = errors.New("ddd: event is incomplete")

	// ErrInvalidSpecification reports a specification that cannot decide:
	// the zero value, a nil specification, or one that was built or
	// extended with a nil rule or with a nil violation. No rule was called.
	ErrInvalidSpecification = errors.New("ddd: specification is invalid")

	// ErrUnappliedEvent reports a payload given to Apply of a
	// [StateChanges] table that no entry of the table accepts. The error
	// names the event. No state change was applied.
	ErrUnappliedEvent = errors.New("ddd: event has no state change")

	// ErrNilApplier reports a nil [EventApplier] given to Record: a nil
	// interface, or an interface that holds a nil pointer. The error names
	// the event. Nothing was recorded.
	ErrNilApplier = errors.New("ddd: applier is nil")

	// ErrAmbiguousStateChange reports a payload given to Apply of a
	// [StateChanges] table that more than one entry of the table accepts.
	// The error names the event. No state change was applied.
	//
	// One event never represents two facts relevant to the business, so
	// each payload type has exactly one state change in the table. Two
	// entries that accept one payload, such as two entries of the same
	// payload type, or an entry of an interface type and an entry of a
	// payload type that implements it, are a mistake in the table.
	ErrAmbiguousStateChange = errors.New("ddd: event has ambiguous state changes")

	// ErrNilStateChange reports a [StateChanges] table that holds an entry
	// built with a nil function, or the zero [StateChange]. Apply of that
	// table returns it for every non-nil payload, so the first event
	// applied finds the mistake; a nil payload gets [ErrNilPayload] first.
	// No state change was applied.
	ErrNilStateChange = errors.New("ddd: state change is nil")
)
