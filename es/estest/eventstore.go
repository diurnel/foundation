package estest

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"sync"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
)

// NewEventStore returns an [es.EventStore] that keeps its streams in
// memory, for tests. It is safe for concurrent use: Append compares the
// expected version and writes the event under one lock, so two appends
// that expect the same version never both succeed.
func NewEventStore() es.EventStore {
	return &eventStore{streams: streams{}}
}

// eventStore is the [es.EventStore] in memory. mu guards streams.
type eventStore struct {
	mu      sync.Mutex
	streams streams
}

// Append writes event at the end of stream when the stream holds expected
// events, and returns an error that matches [es.ErrConflict] otherwise.
func (s *eventStore) Append(_ context.Context, stream ddd.Entity, expected int, event es.StoredEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.streams.append(stream, expected, event)
}

// Read yields the stored events of stream from the version from on, as
// they were when Read was called.
func (s *eventStore) Read(_ context.Context, stream ddd.Entity, from int) iter.Seq2[es.StoredEvent, error] {
	s.mu.Lock()
	defer s.mu.Unlock()

	events := s.streams.from(stream, from)

	return events.all
}

// streams maps the identity of a stream to its stored events, in version
// order. It is not safe for concurrent use; [eventStore] guards it.
type streams map[ddd.Entity]storedEvents

// append writes event at the end of stream when the stream holds expected
// events, and returns an error that matches [es.ErrConflict] otherwise.
func (s streams) append(stream ddd.Entity, expected int, event es.StoredEvent) error {
	current := len(s[stream])
	if current != expected {
		return fmt.Errorf("%w: the stream %s %s is at version %d, not %d", es.ErrConflict, stream.Name(), stream.ID(), current, expected)
	}

	s[stream] = append(s[stream], event)

	return nil
}

// from returns a copy of the stored events of stream from the version from
// on; a version below 1 reads from the first.
func (s streams) from(stream ddd.Entity, from int) storedEvents {
	events := s[stream]
	start := min(max(from-1, 0), len(events))

	return slices.Clone(events[start:])
}

// storedEvents is a run of stored events of one stream, in version order.
type storedEvents []es.StoredEvent

// all yields each event of e, in order, until yield asks to stop.
func (e storedEvents) all(yield func(es.StoredEvent, error) bool) {
	index := 0
	for index < len(e) && yield(e[index], nil) {
		index++
	}
}
