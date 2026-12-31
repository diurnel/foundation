package es

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/diurnel/foundation/ddd"
)

// StreamVersionKey is the key of the metadata under which an event holds
// its version in its stream, as an int: the event [Repository.Save]
// returns holds the version it was appended at, in place of any value the
// function of [WithMetadata] returned there, and [StreamReader.Read], and
// so [Repository.Load], restores each stored event with the version it was
// stored at under this key, in place of any value the stored metadata held
// there.
const StreamVersionKey = "stream-version"

// Evolver is an aggregate that applies a fact of type E decided before,
// such as one restored from its stream. Evolve validates nothing and
// decides nothing.
type Evolver[E ddd.EventNamer] interface {
	Evolve(fact E)
}

// AggregateRepository loads and saves the aggregates A whose facts are of
// type E. It keeps no state between calls: the version of the stream
// travels in the [Revision].
type AggregateRepository[A Evolver[E], E ddd.EventNamer] interface {
	// Load creates the aggregate with the given ID, gives the payload of
	// each stored event of its stream to its Evolve, in stream order, and
	// returns it with a Revision at the version of the last event.
	// [Repository.Load] lists the arguments it refuses, the streams it
	// cannot replay, and how it starts from a snapshot.
	Load(ctx context.Context, id string) (A, Revision[E], error)
	// Save wraps fact into an event of the aggregate of revision, appends
	// it to the stream expecting the version of revision, and returns it.
	// It applies nothing. [Repository.Save] lists the arguments it
	// refuses.
	Save(ctx context.Context, revision Revision[E], fact E) (ddd.Event[E], error)
}

// Repository is the [AggregateRepository] that [NewAggregateRepository]
// builds. It is immutable once built, so it is safe for concurrent use when
// its [EventStore], [Codec] and [SnapshotStore] are, as their contracts
// require. The zero Repository cannot work: its methods return
// [ErrIncompleteRepository].
type Repository[A Evolver[E], E ddd.EventNamer] struct {
	create   func(id string) A
	store    EventStore
	codec    Codec
	reader   *StreamReader[E]
	settings settings[A, E]
}

// NewAggregateRepository returns the repository of the aggregates A whose
// facts are of type E, stored in store under the aggregate name name, with
// their payloads encoded by codec. create builds an aggregate with the
// given ID and no fact applied, as the domain does before its first
// command.
//
// A is a pointer type, so an aggregate whose Evolve would change a copy
// does not compile; T, the type A points to, is inferred, so a call reads
// NewAggregateRepository[*Order, OrderEvent](...).
//
// NewAggregateRepository returns [ErrIncompleteRepository] itself, not an
// error that wraps it, and a nil repository when name is empty, when
// create, store, codec or an option is nil, or when an option was built
// with a missing argument, such as [WithMetadata] given a nil function or
// [WithSnapshots] given the zero [Snapshots]. The compiler cannot refuse
// these: an empty string and a nil function or interface are values of
// their types.
func NewAggregateRepository[A interface {
	*T
	Evolver[E]
}, E ddd.EventNamer, T any](name string, create func(id string) A, store EventStore, codec Codec, options ...Option[A, E]) (*Repository[A, E], error) {
	if name == "" || create == nil || isNil(store) || isNil(codec) {
		return nil, ErrIncompleteRepository
	}

	var (
		configured settings[A, E]
		failure    error
	)

	for _, option := range options {
		failure = cmp.Or(failure, configured.apply(option))
	}

	if failure != nil {
		return nil, failure
	}

	reader := &StreamReader[E]{name: name, store: store, codec: codec}

	return &Repository[A, E]{create: create, store: store, codec: codec, reader: reader, settings: configured}, nil
}

// Load creates the aggregate with the given ID, gives the payload of each
// stored event of its stream, read from version 1 by a [StreamReader] over
// the store and the codec of the repository, to its Evolve, in stream
// order, and returns it with a [Revision] at the version of the last
// event. An empty stream returns the aggregate as create builds it, with a
// valid Revision at version 0, which Save accepts: a handler that creates
// an aggregate calls Load too, as the doc comment of Revision shows, and
// its Save appends the first event of the stream. A payload that the codec
// decodes into a pointer reaches Evolve as the value it points to, the
// type Save stored.
//
// With [WithSnapshots], Load first reads the snapshot of the stream. When
// it has the Version given to [NewSnapshots], Load rebuilds the aggregate
// with restore from its state instead of calling create, reads the stream
// from the snapshot's StreamVersion, checks that the event there has the
// snapshot's EventID, gives Evolve only the events after it, and returns a
// Revision at the version of the last event read, which is at least the
// StreamVersion. Load ignores a snapshot of another Version, silently. It
// drops a snapshot that cannot be read or decoded, that has another name
// than the one given to NewSnapshots, no StreamVersion or no EventID, a
// nil state, whose restore returns a nil aggregate, or whose StreamVersion
// holds no event or an event with another ID, as after an append undone or
// replaced: it gives onError of WithSnapshots an error that matches
// [ErrUnusableSnapshot], and replays the whole stream. When the snapshot
// cannot be used because ctx is done, Load returns the error of ctx
// instead. Load writes no snapshot and no event.
//
// Load checks only the event at the snapshot's StreamVersion. The events
// before it are trusted as the [EventStore] contract keeps them: a stream
// is append-only and the ID of each event is unique, so the event the
// snapshot was taken after, still in its place, vouches for those before
// it.
//
// Before it calls create or reads a store, Load returns
// [ErrIncompleteRepository] for a repository that [NewAggregateRepository]
// did not build, then [ErrNoAggregate] for an empty id.
//
// Load returns [ErrIncompleteRepository] when create returns a nil
// aggregate, and otherwise the first error that [StreamReader.Read] yields:
// one that matches [ErrBrokenStream] for a stream that cannot be restored
// as it was saved, for the causes Read lists, or one that wraps the error
// of the store, with the prefix es:, when reading fails. The aggregate and
// the Revision returned with an error are their zero values: Load never
// returns the zero Revision without an error, and Save refuses it with
// [ErrNoRevision].
func (r *Repository[A, E]) Load(ctx context.Context, id string) (A, Revision[E], error) {
	loaded, err := r.load(ctx, id)

	return loaded.aggregate, loaded.revision, err
}

// load is [Repository.Load], which also returns the ID of the event at
// the version of the Revision, read in the same pass that built the
// aggregate: the last event given to Evolve, or the event the snapshot was
// taken after when none follows it.
func (r *Repository[A, E]) load(ctx context.Context, id string) (rebuilt[A, E], error) {
	if err := r.loadable(id); err != nil {
		return rebuilt[A, E]{}, err
	}

	loaded, err := r.resume(ctx, id)
	if !errors.Is(err, errNoSnapshot) {
		return loaded, err
	}

	return r.rebuild(ctx, id)
}

// rebuilt is what a Load built: the aggregate, its Revision, and the ID of
// the event at the version of the Revision, empty for an empty stream.
type rebuilt[A Evolver[E], E ddd.EventNamer] struct {
	aggregate A
	revision  Revision[E]
	eventID   string
}

// resume rebuilds the aggregate id from the snapshot of its stream and the
// events after it, or returns errNoSnapshot when there is no snapshot to
// start from or the snapshot was dropped.
func (r *Repository[A, E]) resume(ctx context.Context, id string) (rebuilt[A, E], error) {
	stream := r.reader.stream(id)

	resumed, err := r.settings.snapshot(ctx, stream, id)
	if err != nil {
		return rebuilt[A, E]{}, err
	}

	progress := replay[A, E]{aggregate: resumed.aggregate, stream: stream, at: position{version: resumed.version - 1}, anchor: resumed.eventID}

	loaded, err := progress.over(r.reader.Read(ctx, id, resumed.version))
	if errors.Is(err, ErrUnusableSnapshot) {
		return loaded, r.settings.dropSnapshot(err)
	}

	return loaded, err
}

// rebuild creates the aggregate id and gives it every event of its stream.
func (r *Repository[A, E]) rebuild(ctx context.Context, id string) (rebuilt[A, E], error) {
	aggregate := r.create(id)
	if isNil(aggregate) {
		return rebuilt[A, E]{}, ErrIncompleteRepository
	}

	progress := replay[A, E]{aggregate: aggregate, stream: r.reader.stream(id)}

	return progress.over(r.reader.Read(ctx, id, 1))
}

// Save wraps fact into an event of the aggregate of revision with
// [ddd.NewAggregateEvent], encodes its payload with the codec, appends it
// to the stream expecting the version of revision, and returns the event,
// whose metadata holds under [StreamVersionKey] the version it was appended
// at, beside every entry that the function of [WithMetadata], when the
// repository was built with it, reads from ctx. Save calls the Evolve of no
// aggregate.
//
// Before it reads the metadata, encodes or appends anything, Save returns
// [ErrIncompleteRepository] for a repository that [NewAggregateRepository]
// did not build, then [ErrNoRevision] for the zero Revision,
// [ErrForeignRevision] for a Revision of a stream of another aggregate name
// than the repository's, and [ErrPointerFact] for a fact whose dynamic type
// is a pointer, in that order.
//
// Save returns the errors of [ddd.NewAggregateEvent] as they are, an error
// that wraps the one of the codec, and the error of the store as it is,
// one that matches [ErrConflict] when the stream changed since the Load
// that returned revision. The event returned with an error is nil.
func (r *Repository[A, E]) Save(ctx context.Context, revision Revision[E], fact E) (ddd.Event[E], error) {
	if err := r.usable(); err != nil {
		return nil, err
	}

	if err := r.admits(revision, fact); err != nil {
		return nil, err
	}

	version := revision.version + 1

	event, err := ddd.NewAggregateEvent(revision.stream, fact, r.settings.metadataAt(ctx, version))
	if err != nil {
		return nil, err
	}

	data, err := r.codec.Marshal(event.EventName(), fact)
	if err != nil {
		return nil, fmt.Errorf("es: encoding %s: %w", event.EventName(), err)
	}

	stored := StoredEvent{
		EventRecord: ddd.EventRecord{
			ID:         event.ID(),
			Aggregate:  revision.stream,
			Metadata:   event.Metadata(),
			OccurredAt: event.OccurredAt(),
		},
		Name:    event.EventName(),
		Data:    data,
		Version: version,
	}

	if err := r.store.Append(ctx, revision.stream, revision.version, stored); err != nil {
		return nil, err
	}

	return event, nil
}

// usable returns [ErrIncompleteRepository] for a repository that
// [NewAggregateRepository] did not build.
func (r *Repository[A, E]) usable() error {
	if r == nil || r.create == nil {
		return ErrIncompleteRepository
	}

	return nil
}

// loadable returns [ErrIncompleteRepository] for a repository that
// [NewAggregateRepository] did not build and [ErrNoAggregate] for an
// empty id.
func (r *Repository[A, E]) loadable(id string) error {
	if err := r.usable(); err != nil {
		return err
	}

	if id == "" {
		return ErrNoAggregate
	}

	return nil
}

// admits returns [ErrNoRevision] for the zero revision,
// [ErrForeignRevision] for a revision of a stream of another aggregate
// name, and [ErrPointerFact] for a fact whose dynamic type is a pointer.
func (r *Repository[A, E]) admits(revision Revision[E], fact E) error {
	if revision.stream == (ddd.Entity{}) {
		return ErrNoRevision
	}

	if !r.reader.owns(revision.stream) {
		return ErrForeignRevision
	}

	if isPointer(fact) {
		return ErrPointerFact
	}

	return nil
}

// snapshotted reports whether [NewAggregateRepository] built r with
// [WithSnapshots].
func (r *Repository[A, E]) snapshotted() bool {
	return r.usable() == nil && r.settings.snapshotted()
}

// takeSnapshot loads the aggregate id and writes its snapshot at the
// version Load returned, after the event read there in the same pass that
// built the aggregate, with the [Snapshots] of [WithSnapshots]. A second
// read could find another event at that version, one appended after the
// event the state holds was undone, and pair the state with it.
func (r *Repository[A, E]) takeSnapshot(ctx context.Context, id string) error {
	loaded, err := r.load(ctx, id)
	if err != nil {
		return fmt.Errorf("es: loading %q for its snapshot: %w", id, err)
	}

	return r.keepSnapshot(ctx, id, loaded)
}

// keepSnapshot writes the snapshot of loaded, the aggregate id, or returns
// why it cannot: an empty stream holds no event to take it after.
func (r *Repository[A, E]) keepSnapshot(ctx context.Context, id string, loaded rebuilt[A, E]) error {
	revision := loaded.revision
	if revision.version < 1 {
		return fmt.Errorf("es: the stream of %q holds no event to take a snapshot after", id)
	}

	taken := resumption[A]{aggregate: loaded.aggregate, version: revision.version, eventID: loaded.eventID}
	if err := r.settings.keepSnapshot(ctx, revision.stream, taken); err != nil {
		return fmt.Errorf("es: writing the snapshot of %q at version %d: %w", id, revision.version, err)
	}

	return nil
}

// owns reports whether event belongs to an aggregate of the name of r.
func (r *Repository[A, E]) owns(event ddd.Event[E]) bool {
	return r.reader.owns(ddd.NewEntity(event.AggregateID(), event.AggregateName()))
}

// replay is the progress of a Load: the aggregate being rebuilt, its
// stream, the position of the last event read, the ID that the first event
// read must carry when the aggregate was rebuilt from a snapshot taken
// after that event, empty otherwise, and the error that stopped the
// replay.
type replay[A Evolver[E], E ddd.EventNamer] struct {
	aggregate A
	stream    ddd.Entity
	at        position
	anchor    string
	err       error
}

// position is where a replay stands in its stream: the version of the
// last event read and its ID, empty before the first event.
type position struct {
	version int
	eventID string
}

// after returns the position of the event eventID, the one after p.
func (p position) after(eventID string) position {
	return position{version: p.version + 1, eventID: eventID}
}

// over gives each event of events to the aggregate and returns the
// result. It stops reading at the first error, so nothing after it is
// decoded.
func (p replay[A, E]) over(events iter.Seq2[ddd.Event[E], error]) (rebuilt[A, E], error) {
	next, stop := iter.Pull2(events)
	defer stop()

	for item, more := p.pull(next); more; item, more = p.pull(next) {
		p = p.with(item.event, item.err)
	}

	return p.result()
}

// pull returns what next yields, or reports that there is nothing more
// once the replay stopped on an error.
func (p replay[A, E]) pull(next func() (ddd.Event[E], error, bool)) (pulled[E], bool) {
	if p.err != nil {
		return pulled[E]{}, false
	}

	event, err, more := next()

	return pulled[E]{event: event, err: err}, more
}

// pulled is one step of a stream read: the restored event, or the error
// that stopped the read.
type pulled[E ddd.EventNamer] struct {
	event ddd.Event[E]
	err   error
}

// with gives the payload of event to the aggregate, checks it against the
// anchor when one is left, or keeps err when reading the event failed.
func (p replay[A, E]) with(event ddd.Event[E], err error) replay[A, E] {
	if err != nil {
		return replay[A, E]{stream: p.stream, at: p.at, err: err}
	}

	if p.anchor != "" {
		return p.anchored(event)
	}

	p.aggregate.Evolve(event.Payload())

	return replay[A, E]{aggregate: p.aggregate, stream: p.stream, at: p.at.after(event.ID())}
}

// anchored checks that event, the first one read after a snapshot, is the
// event the snapshot was taken after, and gives it to no Evolve: the state
// of the snapshot holds it already.
func (p replay[A, E]) anchored(event ddd.Event[E]) replay[A, E] {
	if event.ID() != p.anchor {
		return replay[A, E]{stream: p.stream, at: p.at, err: fmt.Errorf("%w: version %d of %s %q is event %q, not the event %q of the snapshot", ErrUnusableSnapshot, p.at.version+1, p.stream.Name(), p.stream.ID(), event.ID(), p.anchor)}
	}

	return replay[A, E]{aggregate: p.aggregate, stream: p.stream, at: p.at.after(event.ID())}
}

// result returns the aggregate, its [Revision] and the ID of the last
// event read, or the error that stopped the replay with their zero values.
// An anchor still left means that the stream holds no event where the
// snapshot was taken.
func (p replay[A, E]) result() (rebuilt[A, E], error) {
	if p.err == nil && p.anchor != "" {
		p.err = fmt.Errorf("%w: %s %q holds no event at version %d, the stream version of the snapshot", ErrUnusableSnapshot, p.stream.Name(), p.stream.ID(), p.at.version+1)
	}

	if p.err != nil {
		return rebuilt[A, E]{}, p.err
	}

	return rebuilt[A, E]{aggregate: p.aggregate, revision: Revision[E]{stream: p.stream, version: p.at.version}, eventID: p.at.eventID}, nil
}
