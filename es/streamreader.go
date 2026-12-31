package es

import (
	"context"
	"fmt"
	"iter"
	"reflect"

	"github.com/diurnel/foundation/ddd"
)

// StreamReader reads the events of the streams of one aggregate name and
// restores each one as an event of E, for a projection or a tool that
// needs the events themselves rather than the aggregate they rebuild.
// [Repository.Load] reads each stream through it. It is immutable once
// built, so it is safe for concurrent use when its [EventStore] and
// [Codec] are, as their contracts require. The zero StreamReader cannot
// work: its Read yields [ErrIncompleteReader].
type StreamReader[E ddd.EventNamer] struct {
	name  string
	store EventStore
	codec Codec
}

// NewStreamReader returns the reader of the streams that store keeps under
// the aggregate name name, whose payloads codec decodes into facts of type
// E.
//
// NewStreamReader returns [ErrIncompleteReader] itself, not an error that
// wraps it, and a nil reader when name is empty or when store or codec is
// nil, a typed nil included. The compiler cannot refuse these: an empty
// string and a nil interface or pointer are values of their types.
func NewStreamReader[E ddd.EventNamer](name string, store EventStore, codec Codec) (*StreamReader[E], error) {
	if name == "" || isNil(store) || isNil(codec) {
		return nil, ErrIncompleteReader
	}

	return &StreamReader[E]{name: name, store: store, codec: codec}, nil
}

// Read yields, in stream order, each stored event of the stream of the
// aggregate id whose version is from or later, restored with
// [ddd.RestoreEvent], its metadata holding its version in the stream under
// [StreamVersionKey], in place of any value the stored metadata held
// there. A from below 1 reads from 1, the first version of a stream. Read
// is lazy: it reads the store only when the sequence is ranged over, and
// again at each range.
//
// Before it reads the store, Read yields [ErrIncompleteReader] once for a
// reader that [NewStreamReader] did not build, such as the zero value or a
// nil pointer, then [ErrNoAggregate] once for an empty id.
//
// Read yields an error that matches [ErrBrokenStream] when the versions of
// the stored events are not consecutive from from, when a stored event
// belongs to another aggregate than the one of the stream, when a payload
// cannot be decoded, is still a pointer or not a fact of type E once a
// pointer is dereferenced, or has another EventName than the name stored
// with it, when ddd.RestoreEvent refuses a stored event, or when the Read
// of the store returns a nil sequence; and an error that wraps the one of
// the store, with the prefix es:, when reading fails. An error is yielded
// with a nil event, and nothing follows it.
func (r *StreamReader[E]) Read(ctx context.Context, id string, from int) iter.Seq2[ddd.Event[E], error] {
	if err := r.readable(id); err != nil {
		return only[E](err)
	}

	return r.read(ctx, r.stream(id), max(from, 1))
}

// stream returns the identity of the stream of the aggregate id.
func (r *StreamReader[E]) stream(id string) ddd.Entity {
	return ddd.NewEntity(id, r.name)
}

// owns reports whether stream is a stream of the aggregate name of the
// reader.
func (r *StreamReader[E]) owns(stream ddd.Entity) bool {
	return stream.Name() == r.name
}

// readable returns [ErrIncompleteReader] for a reader that
// [NewStreamReader] did not build and [ErrNoAggregate] for an empty id.
func (r *StreamReader[E]) readable(id string) error {
	if r == nil || r.store == nil || r.codec == nil || r.name == "" {
		return ErrIncompleteReader
	}

	if id == "" {
		return ErrNoAggregate
	}

	return nil
}

// read returns the sequence of the restored events of stream from version
// from on, as Read describes; it reads the store only when the sequence is
// ranged over.
func (r *StreamReader[E]) read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[ddd.Event[E], error] {
	return func(yield func(ddd.Event[E], error) bool) {
		r.walk(ctx, stream, from, yield)
	}
}

// walk reads stream from version from on and gives each restored event,
// or the error that stops the walk, to yield.
func (r *StreamReader[E]) walk(ctx context.Context, stream ddd.Entity, from int, yield func(ddd.Event[E], error) bool) {
	stored := r.store.Read(ctx, stream, from)
	if stored == nil {
		yield(nil, fmt.Errorf("%w: the store returned no sequence of events", ErrBrokenStream))

		return
	}

	next, stop := iter.Pull2(stored)
	defer stop()

	walk := &cursor[E]{codec: r.codec, stream: stream, version: from, next: next, yield: yield}
	for walk.step() {
	}
}

// only returns the sequence that yields err once, with a nil event.
func only[E ddd.EventNamer](err error) iter.Seq2[ddd.Event[E], error] {
	return func(yield func(ddd.Event[E], error) bool) {
		yield(nil, err)
	}
}

// cursor walks a stream pulled from a store: it restores each stored event
// and gives it to yield.
type cursor[E ddd.EventNamer] struct {
	codec   Codec
	stream  ddd.Entity
	version int
	next    func() (StoredEvent, error, bool)
	yield   func(ddd.Event[E], error) bool
}

// step restores the next stored event and yields it, or yields the error
// of the store wrapped with es: when reading failed. It reports whether
// the walk goes on: the stream holds more, nothing failed, and the
// consumer wants more.
func (c *cursor[E]) step() bool {
	stored, err, more := c.next()
	if !more {
		return false
	}

	if err != nil {
		c.yield(nil, fmt.Errorf("es: reading the stream: %w", err))

		return false
	}

	event, err := c.restore(stored)
	c.version++

	return c.yield(event, err) && err == nil
}

// restore rebuilds the event that stored holds, at the version and in the
// stream the cursor expects, or returns why it cannot.
func (c *cursor[E]) restore(stored StoredEvent) (ddd.Event[E], error) {
	if stored.Version != c.version {
		return nil, fmt.Errorf("%w: found version %d where %d was expected", ErrBrokenStream, stored.Version, c.version)
	}

	if stored.Aggregate != c.stream {
		return nil, fmt.Errorf("%w: version %d belongs to %s %q, not to %s %q", ErrBrokenStream, stored.Version, stored.Aggregate.Name(), stored.Aggregate.ID(), c.stream.Name(), c.stream.ID())
	}

	decoded, err := c.codec.Unmarshal(stored.Name, stored.Data)
	if err != nil {
		return nil, fmt.Errorf("%w: version %d: %w", ErrBrokenStream, stored.Version, err)
	}

	return restoreFact[E](stored, decoded)
}

// restoreFact rebuilds the event of stored around decoded, the payload the
// codec returned, dereferenced first when it is a pointer. A value still a
// pointer after that one dereference, such as a **T, is no fact value: a
// fact is stored and restored as a value, so a pointer would reach Evolve
// as another type than the one the aggregate applied.
//
// The compiler cannot refuse the type of a stored payload: the [Codec] is
// one port for every aggregate, so its Unmarshal returns any, and the type
// is known only when the stream is read. The pointer check and the
// assertion to E are that check, and [ErrBrokenStream] their sentinel.
func restoreFact[E ddd.EventNamer](stored StoredEvent, decoded any) (ddd.Event[E], error) {
	value := dereference(decoded)
	if isPointer(value) {
		return nil, fmt.Errorf("%w: version %d: %T points to a pointer, not to a fact value", ErrBrokenStream, stored.Version, decoded)
	}

	fact, ok := value.(E)
	if !ok {
		return nil, fmt.Errorf("%w: version %d: %T is not a fact of the aggregate", ErrBrokenStream, stored.Version, decoded)
	}

	event, err := ddd.RestoreEvent(fact, stamped(stored))
	if err != nil {
		return nil, fmt.Errorf("%w: version %d: %w", ErrBrokenStream, stored.Version, err)
	}

	if event.EventName() != stored.Name {
		return nil, fmt.Errorf("%w: version %d: the payload is named %q, stored as %q", ErrBrokenStream, stored.Version, event.EventName(), stored.Name)
	}

	return event, nil
}

// stamped returns the record of stored with a new metadata that holds the
// entries stored with the event and, under [StreamVersionKey], its version
// in the stream, in place of any value stored under that key. The metadata
// of stored is only read: it may belong to the store.
func stamped(stored StoredEvent) ddd.EventRecord {
	return ddd.EventRecord{
		ID:         stored.ID,
		Aggregate:  stored.Aggregate,
		Metadata:   withVersion(stored.Metadata, stored.Version),
		OccurredAt: stored.OccurredAt,
	}
}

// withVersion returns a new metadata that holds every entry of kept and,
// under [StreamVersionKey], version in place of any value kept holds
// there. It reads kept only through its methods.
func withVersion(kept ddd.Metadata, version int) ddd.Metadata {
	metadata := ddd.Metadata{}
	for _, key := range kept.Keys() {
		metadata.Set(key, kept.Get(key))
	}

	metadata.Set(StreamVersionKey, version)

	return metadata
}

// dereference returns the value decoded points to when it is a pointer
// that is not nil, and decoded itself otherwise. A nil pointer is returned
// as nil, which is no fact of any aggregate. It uses reflect because the
// compiler cannot know the type a [Codec] decoded: Unmarshal returns any,
// so a pointer is seen only when the program runs.
func dereference(decoded any) any {
	value := reflect.ValueOf(decoded)
	if value.Kind() != reflect.Pointer {
		return decoded
	}

	if value.IsNil() {
		return nil
	}

	return value.Elem().Interface()
}
