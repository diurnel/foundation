package ddd

import "errors"

var (
	// ErrNilHandler reports a nil handler given to Subscribe or to On: a
	// nil interface, an interface that holds a nil function, pointer, map,
	// slice or channel, or a nil function. Nothing was subscribed.
	ErrNilHandler = errors.New("ddd: handler is nil")

	// ErrForeignEvent reports a handler given to On whose payload type P
	// cannot be assigned to the event type E of the dispatcher: a type
	// that is not a payload of E, or an interface not every value of which
	// is an E, such as any. Nothing was subscribed.
	ErrForeignEvent = errors.New("ddd: event is foreign to the dispatcher")

	// ErrNilEvent reports a nil event among the events given to Publish: a
	// nil interface, or an interface that holds a nil pointer. No handler
	// was called, not even for the events that came before it.
	ErrNilEvent = errors.New("ddd: event is nil")

	// ErrNilContext reports a nil context given to Publish. No handler was
	// called, and the events were not looked at.
	ErrNilContext = errors.New("ddd: context is nil")

	// ErrNilPayload reports a nil payload given to NewEvent, to
	// NewAggregateEvent or to RestoreEvent: a nil interface, or a nil
	// pointer, function, map, slice or channel held as the payload. No event
	// was created or restored. The compiler cannot refuse it: a nil
	// interface or a nil pointer is a value of the payload type.
	ErrNilPayload = errors.New("ddd: payload is nil")

	// ErrOpaquePayload reports a payload given to NewEvent, to
	// NewAggregateEvent or to RestoreEvent whose type, or the type its
	// pointer points to, embeds, at any depth of embedded structs, a value
	// of a kind that can be nil: an interface, a pointer, a map, a slice, a
	// function, a channel or an unsafe pointer. A named field of any kind is
	// free. The check is on the type alone: such a payload is
	// refused even when its type declares its own EventName and even when
	// the embedded field is not nil. No method of the payload was called,
	// and no event was created or restored.
	//
	// The compiler cannot refuse such a payload: Go counts the methods
	// promoted from an embedded field in the method set of a struct, so a
	// struct that embeds a nil value of one of those kinds satisfies
	// [EventNamer], and calling its EventName may panic.
	ErrOpaquePayload = errors.New("ddd: payload is not plain data")

	// ErrUnnamedEvent reports a payload given to NewEvent, to
	// NewAggregateEvent or to RestoreEvent whose EventName returns the empty
	// string. No event was created or restored. The compiler cannot refuse
	// it: what a method returns is known only when the program runs.
	ErrUnnamedEvent = errors.New("ddd: event has no name")

	// ErrIncompleteEvent reports an [EventRecord] given to RestoreEvent
	// whose ID is empty or whose OccurredAt is the zero time, or an
	// [Entity] given to NewAggregateEvent whose ID or name is empty. No
	// event was restored or created. The compiler cannot refuse them: an
	// empty string and a zero time are valid values of their types.
	ErrIncompleteEvent = errors.New("ddd: event is incomplete")

	// ErrInvalidSpecification reports a specification that cannot decide:
	// the zero value, a nil specification, or one that was built or
	// extended with a nil rule or with a nil violation. No rule was called.
	ErrInvalidSpecification = errors.New("ddd: specification is invalid")
)
