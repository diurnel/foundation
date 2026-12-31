package es

import (
	"context"
	"errors"
	"fmt"

	"github.com/diurnel/foundation/ddd"
)

// errNoSnapshot tells [Repository.Load] that it has no snapshot to start
// from. It does not leave the package: Load replays the whole stream.
var errNoSnapshot = errors.New("es: no snapshot to start from")

// Snapshots says how the state S of an aggregate A is kept in a
// [SnapshotStore] and how the aggregate is rebuilt from it. Given to
// [WithSnapshots], it makes [Repository.Load] start from the snapshot of
// a stream, and the handler of [NewSnapshotter] write that snapshot. Its
// fields are unexported, so only [NewSnapshots] builds one that works; the
// zero Snapshots makes [NewAggregateRepository] return
// [ErrIncompleteRepository].
type Snapshots[A any, S any] struct {
	format  snapshotFormat[S]
	store   SnapshotStore
	state   func(A) S
	restore func(id string, state S) A
}

// NewSnapshots returns the snapshot configuration of the aggregates A
// whose state S store keeps, encoded by codec under the name name. state
// returns the state of an aggregate; restore rebuilds the aggregate with
// the given ID from a state, as the events up to the snapshot would have
// built it. version is the version of the shape of S: a snapshot kept
// with another version is ignored, so a change to S that old snapshots
// cannot be decoded into is made with a new version.
//
// A is a pointer type, as for [NewAggregateRepository]; T, the type A
// points to, is inferred.
//
// NewSnapshots returns [ErrIncompleteSnapshotter] itself, not an error
// that wraps it, and the zero Snapshots when name is empty or when store,
// codec, state or restore is nil, a typed nil included. The compiler
// cannot refuse these: an empty string and a nil function or interface
// are values of their types.
func NewSnapshots[A interface{ *T }, S any, T any](name string, store SnapshotStore, codec Codec, state func(A) S, restore func(id string, state S) A, version int) (Snapshots[A, S], error) {
	if name == "" || isNil(store) || isNil(codec) || state == nil || restore == nil {
		return Snapshots[A, S]{}, ErrIncompleteSnapshotter
	}

	format := snapshotFormat[S]{name: name, version: version, codec: codec}

	return Snapshots[A, S]{format: format, store: store, state: state, restore: restore}, nil
}

// complete reports whether [NewSnapshots] built s.
func (s Snapshots[A, S]) complete() bool {
	return s.store != nil
}

// start returns the aggregate id rebuilt from the snapshot of stream, with
// where its stream goes on. It returns errNoSnapshot when no snapshot is
// kept or when the one kept has another Version than s, and an error that
// matches [ErrUnusableSnapshot] when the snapshot cannot be read, has
// another name than s, holds no StreamVersion or no EventID, cannot be
// decoded into S, or restore returns a nil aggregate.
func (s Snapshots[A, S]) start(ctx context.Context, stream ddd.Entity, id string) (resumption[A], error) {
	stored, found, err := s.store.Load(ctx, stream)
	if err != nil {
		return resumption[A]{}, fmt.Errorf("%w: reading the snapshot of %s %q: %w", ErrUnusableSnapshot, stream.Name(), stream.ID(), err)
	}

	if !found || stored.Version != s.format.version {
		return resumption[A]{}, errNoSnapshot
	}

	state, err := s.format.decode(stored)
	if err != nil {
		return resumption[A]{}, fmt.Errorf("%w: the snapshot of %s %q: %w", ErrUnusableSnapshot, stream.Name(), stream.ID(), err)
	}

	aggregate := s.restore(id, state)
	if isNil(aggregate) {
		return resumption[A]{}, fmt.Errorf("%w: restore returned a nil aggregate for %s %q", ErrUnusableSnapshot, stream.Name(), stream.ID())
	}

	return resumption[A]{aggregate: aggregate, version: stored.StreamVersion, eventID: stored.EventID}, nil
}

// keep writes to the store the snapshot of taken: the state of its
// aggregate, encoded by the codec under the name and the Version of s,
// at its version of stream, after the event with its eventID.
func (s Snapshots[A, S]) keep(ctx context.Context, stream ddd.Entity, taken resumption[A]) error {
	stored, err := s.format.encode(s.state(taken.aggregate))
	if err != nil {
		return err
	}

	stored.StreamVersion, stored.EventID = taken.version, taken.eventID

	return s.store.Save(ctx, stream, stored)
}

// snapshotFormat is how the state S is encoded: the name the codec
// encodes it under and the version of its shape.
type snapshotFormat[S any] struct {
	name    string
	version int
	codec   Codec
}

// encode returns the snapshot of state, with the name and the version of
// the format and no stream position, or the error of the codec.
func (f snapshotFormat[S]) encode(state S) (StoredSnapshot, error) {
	data, err := f.codec.Marshal(f.name, state)
	if err != nil {
		return StoredSnapshot{}, fmt.Errorf("encoding %s: %w", f.name, err)
	}

	return StoredSnapshot{Name: f.name, Data: data, Version: f.version}, nil
}

// decode returns the state stored holds, or why it cannot: another name
// than the format's, no stream position or event to check it by, a codec
// that fails, a nil value, or a value that is not an S, itself or once a
// pointer is dereferenced.
//
// The compiler cannot refuse the type of a decoded state: the [Codec] is
// one port for every type, so its Unmarshal returns any, and the type is
// known only when the snapshot is read.
func (f snapshotFormat[S]) decode(stored StoredSnapshot) (S, error) {
	var zero S

	if stored.Name != f.name {
		return zero, fmt.Errorf("it is named %q, not %q", stored.Name, f.name)
	}

	if stored.StreamVersion < 1 || stored.EventID == "" {
		return zero, fmt.Errorf("it holds stream version %d and event ID %q, which name no event", stored.StreamVersion, stored.EventID)
	}

	decoded, err := f.codec.Unmarshal(stored.Name, stored.Data)
	if err != nil {
		return zero, fmt.Errorf("decoding %s: %w", stored.Name, err)
	}

	return stateOf[S](decoded)
}

// stateOf returns decoded as an S, or the value it points to as an S. A
// nil decoded, a typed nil included, is no state: restore would receive
// nothing to rebuild the aggregate from.
func stateOf[S any](decoded any) (S, error) {
	if isNil(decoded) {
		var zero S

		return zero, fmt.Errorf("the codec decoded %T, a nil state", decoded)
	}

	if state, ok := decoded.(S); ok {
		return state, nil
	}

	state, ok := dereference(decoded).(S)
	if !ok {
		return state, fmt.Errorf("%T is not the state of the aggregate", decoded)
	}

	return state, nil
}

// resumption is an aggregate at a version of its stream, with the ID of
// the event there: rebuilt from a snapshot taken at that version, or to be
// kept in one.
type resumption[A any] struct {
	aggregate A
	version   int
	eventID   string
}

// snapshotting is what a repository keeps of the [Snapshots] given to
// [WithSnapshots]: their start and keep methods, which hide the type of
// the state so the repository is not generic over it, both nil without
// WithSnapshots, and the function that receives why a snapshot was
// dropped.
type snapshotting[A any] struct {
	source  func(ctx context.Context, stream ddd.Entity, id string) (resumption[A], error)
	sink    func(ctx context.Context, stream ddd.Entity, taken resumption[A]) error
	onError func(error)
}

// newSnapshotting returns the snapshot configuration of a repository that
// starts from the snapshots of snapshots and gives onError why it dropped
// one; a nil onError discards.
func newSnapshotting[A any, S any](snapshots Snapshots[A, S], onError func(error)) snapshotting[A] {
	if onError == nil {
		onError = discard
	}

	return snapshotting[A]{source: snapshots.start, sink: snapshots.keep, onError: onError}
}

// configured reports whether the repository was built with
// [WithSnapshots].
func (s snapshotting[A]) configured() bool {
	return s.sink != nil
}

// keep writes the snapshot of taken for stream, as [Snapshots.keep]
// says.
func (s snapshotting[A]) keep(ctx context.Context, stream ddd.Entity, taken resumption[A]) error {
	return s.sink(ctx, stream, taken)
}

// start returns the aggregate id rebuilt from the snapshot of stream, or
// errNoSnapshot when the repository has no snapshot configuration, no
// snapshot is kept, or the snapshot was dropped, after it gave why to
// onError. When the snapshot could not be used and ctx is done, it returns
// the error of ctx instead: the snapshot was not dropped, the Load was
// cancelled.
func (s snapshotting[A]) start(ctx context.Context, stream ddd.Entity, id string) (resumption[A], error) {
	if s.source == nil {
		return resumption[A]{}, errNoSnapshot
	}

	resumed, err := s.source(ctx, stream, id)
	if err == nil {
		return resumed, nil
	}

	if ctx.Err() != nil {
		return resumption[A]{}, ctx.Err()
	}

	return resumption[A]{}, s.drop(err)
}

// drop gives err to onError, unless it is errNoSnapshot, and returns
// errNoSnapshot.
func (s snapshotting[A]) drop(err error) error {
	if !errors.Is(err, errNoSnapshot) {
		s.onError(err)
	}

	return errNoSnapshot
}

// discard is the onError of [WithSnapshots] given nil.
func discard(error) {}
