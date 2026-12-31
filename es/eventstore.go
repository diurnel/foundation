package es

import (
	"context"
	"iter"

	"github.com/diurnel/foundation/ddd"
)

// EventStore keeps the streams of events of the aggregates. A stream is
// identified by a [ddd.Entity]: the name of the repository and the ID of
// the aggregate. An adapter for a database implements it. An implementation
// must be safe for concurrent use: one repository serves every request.
type EventStore interface {
	// Append writes event at the end of stream only when the stream is at
	// version expected, the version of its last event, 0 for an empty
	// stream. It checks the version and writes the event in one atomic
	// operation, so two appends that expect the same version never both
	// succeed. When the stream is not at version expected, it writes
	// nothing and returns an error that matches [ErrConflict] under
	// [errors.Is]. The store numbers nothing: event carries its version.
	Append(ctx context.Context, stream ddd.Entity, expected int, event StoredEvent) error
	// Read yields, in version order, the stored events of stream whose
	// Version is from or later. It never returns a nil sequence: an empty
	// stream is a sequence that yields nothing, and a [StreamReader]
	// reports a nil sequence as [ErrBrokenStream]. An error of the store is
	// yielded with the zero StoredEvent, and nothing follows it.
	Read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[StoredEvent, error]
}

// StoredEvent is what an [EventStore] keeps of one event.
type StoredEvent struct {
	// EventRecord holds the ID, the aggregate, the metadata and the
	// instant of the event.
	ddd.EventRecord
	// Name is the name of the event, the one its payload gives; it is also
	// the name the [Codec] encoded the payload under.
	Name string
	// Data is the payload as the Codec encoded it.
	Data []byte
	// Version is the version of the event in its stream: 1 for the first.
	Version int
}
