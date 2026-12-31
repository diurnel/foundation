package es

import (
	"context"

	"github.com/diurnel/foundation/ddd"
)

// snapshotter is the handler that [NewSnapshotter] returns.
type snapshotter[A Evolver[E], E ddd.EventNamer] struct {
	repository *Repository[A, E]
	policy     Policy[E]
	onError    func(error)
}

// NewSnapshotter returns the handler that takes a snapshot of an aggregate
// as a reaction to one of its saved and published events, when policy is
// satisfied by the event. It writes with the [Snapshots] given to the
// [WithSnapshots] of repository, the one [NewAggregateRepository] built,
// so the snapshots it writes are the ones the Load of repository reads.
//
// Its HandleEvent does nothing for a nil event, a typed nil included, for
// an event whose AggregateName is not the aggregate name of repository,
// or when policy is not satisfied: it neither loads the aggregate nor
// writes a snapshot. Otherwise it loads the aggregate of the event's
// AggregateID through repository, from what is stored and never from an
// aggregate a handler holds, keeps the ID of the stored event at the
// version Load returned, read in the same pass that built the aggregate,
// encodes the state of the aggregate with the codec of the Snapshots, and
// writes it with that version as its StreamVersion, that ID as its
// EventID and the Version given to [NewSnapshots].
//
// A snapshot is a cache: when loading, reading, encoding or writing
// fails, or the stream holds no event, HandleEvent gives the error to
// onError, one that matches [ErrBrokenStream] among them, and returns
// nil, so the publish that delivered the event and the command behind it
// do not fail. A snapshot dropped while loading goes to the onError of
// WithSnapshots, as for Load. onError is called from the goroutine that
// called HandleEvent; a nil onError discards the errors.
//
// The handler runs inside the publish, before the cycle commits, so a
// snapshot written outside the transaction of the [EventStore] outlives
// an event that is rolled back; Load drops it, and the [SnapshotStore]
// replaces it only with a snapshot at a higher StreamVersion. docs/es.md
// says where to write snapshots.
//
// The handler keeps no state between events, so it is safe for concurrent
// use when its repository, the functions of its policy and onError are.
// Two snapshots of one stream written at once leave the one with the
// higher StreamVersion, as [SnapshotStore] requires.
//
// A is a pointer type, as for NewAggregateRepository; T, the type A points
// to, is inferred.
//
// NewSnapshotter returns [ErrIncompleteSnapshotter] itself, not an error
// that wraps it, and a nil handler when repository is nil or was not built
// by NewAggregateRepository, when it was built without WithSnapshots, or
// when policy is the zero [Policy], which [EveryEvents], [OnTerminal] and
// [AnyPolicy] return for an argument that cannot work. The compiler cannot
// refuse these: a nil pointer, a repository built without an option and
// the zero value of a struct are values of their types.
func NewSnapshotter[A interface {
	*T
	Evolver[E]
}, E ddd.EventNamer, T any](repository *Repository[A, E], policy Policy[E], onError func(error)) (ddd.EventHandler[E], error) {
	if !repository.snapshotted() || policy.isZero() {
		return nil, ErrIncompleteSnapshotter
	}

	if onError == nil {
		onError = discard
	}

	return &snapshotter[A, E]{repository: repository, policy: policy, onError: onError}, nil
}

// HandleEvent takes the snapshot of the aggregate of event when the
// policy is satisfied by it, as [NewSnapshotter] says, and returns nil.
func (s *snapshotter[A, E]) HandleEvent(ctx context.Context, event ddd.Event[E]) error {
	if isNil(event) || !s.repository.owns(event) || !s.policy.satisfiedBy(event) {
		return nil
	}

	if err := s.repository.takeSnapshot(ctx, event.AggregateID()); err != nil {
		s.onError(err)
	}

	return nil
}
