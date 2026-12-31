package es

import (
	"context"
	"maps"

	"github.com/diurnel/foundation/ddd"
)

// Option changes how [NewAggregateRepository] builds a repository of the
// aggregates A whose facts are of type E, and is generic so that an option
// built for another aggregate does not compile; NewAggregateRepository
// lists the options it refuses.
type Option[A Evolver[E], E ddd.EventNamer] func(*settings[A, E]) error

// WithMetadata makes [Repository.Save] give the event it returns every
// entry of the metadata that from reads from the context of the Save,
// beside [StreamVersionKey], whose value Save sets in place of any value
// from returns under that key. A nil Metadata adds no entry.
//
// Save calls from after the refusals of es that [Repository.Save] lists and
// before [ddd.NewAggregateEvent] checks the fact, so from runs for a fact
// that ddd then refuses. Save copies the entries from returns, not the
// values they hold: a change to the returned map after the call does not
// reach the event, and a change inside a value it holds does. A second
// WithMetadata given to the same repository replaces the first.
//
// A nil from makes [NewAggregateRepository] return
// [ErrIncompleteRepository].
func WithMetadata[A Evolver[E], E ddd.EventNamer](from func(context.Context) ddd.Metadata) Option[A, E] {
	return func(s *settings[A, E]) error {
		if from == nil {
			return ErrIncompleteRepository
		}

		s.metadata = from

		return nil
	}
}

// WithSnapshots makes [Repository.Load] start from the snapshot that the
// store of snapshots keeps for the stream, rather than from its first
// event, and gives onError why it dropped a snapshot it could not use. A
// snapshot is a cache that only shortens a Load: whatever happens to it,
// Load returns the aggregate the whole stream builds, and writes nothing.
// [Repository.Load] says which snapshot it uses and which it drops.
// [NewSnapshotter] writes the snapshots that Load reads.
//
// Load calls onError from the goroutine that called it, once per snapshot
// dropped; a nil onError discards the errors. A second WithSnapshots given
// to the same repository replaces the first.
//
// The zero Snapshots, which [NewSnapshots] never returns, makes
// [NewAggregateRepository] return [ErrIncompleteRepository].
func WithSnapshots[A Evolver[E], E ddd.EventNamer, S any](snapshots Snapshots[A, S], onError func(error)) Option[A, E] {
	return func(s *settings[A, E]) error {
		if !snapshots.complete() {
			return ErrIncompleteRepository
		}

		s.snapshots = newSnapshotting(snapshots, onError)

		return nil
	}
}

// settings gathers what the options of a repository set: metadata is the
// function given to [WithMetadata], nil without it, and snapshots the
// configuration given to [WithSnapshots], with no source without it.
type settings[A Evolver[E], E ddd.EventNamer] struct {
	metadata  func(context.Context) ddd.Metadata
	snapshots snapshotting[A]
}

// apply runs option on s, and returns [ErrIncompleteRepository] for a nil
// option.
func (s *settings[A, E]) apply(option Option[A, E]) error {
	if option == nil {
		return ErrIncompleteRepository
	}

	return option(s)
}

// metadataAt returns the metadata of a new event at version: a copy of
// what the function of [WithMetadata] reads from ctx, when there is one,
// with version under [StreamVersionKey].
func (s *settings[A, E]) metadataAt(ctx context.Context, version int) ddd.Metadata {
	metadata := ddd.Metadata{}
	if s.metadata != nil {
		maps.Copy(metadata, s.metadata(ctx))
	}

	metadata.Set(StreamVersionKey, version)

	return metadata
}

// snapshot returns the aggregate id rebuilt from the snapshot of stream,
// or errNoSnapshot when there is none to start from, as
// [snapshotting.start] says.
func (s *settings[A, E]) snapshot(ctx context.Context, stream ddd.Entity, id string) (resumption[A], error) {
	return s.snapshots.start(ctx, stream, id)
}

// dropSnapshot gives err, why a snapshot was dropped, to the onError of
// [WithSnapshots], and returns errNoSnapshot.
func (s *settings[A, E]) dropSnapshot(err error) error {
	return s.snapshots.drop(err)
}

// snapshotted reports whether the repository was built with
// [WithSnapshots].
func (s *settings[A, E]) snapshotted() bool {
	return s.snapshots.configured()
}

// keepSnapshot writes the snapshot of taken for stream with the
// [Snapshots] given to [WithSnapshots].
func (s *settings[A, E]) keepSnapshot(ctx context.Context, stream ddd.Entity, taken resumption[A]) error {
	return s.snapshots.keep(ctx, stream, taken)
}
