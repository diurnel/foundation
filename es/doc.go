// Package es is the persistence model that stores the aggregates of ddd as
// streams of events and rebuilds them by replaying their streams. It
// imports only the Go standard library and ddd.
//
// An [AggregateRepository] loads an aggregate by giving each stored fact to
// its Evolve, in stream order, and returns it with a [Revision]; it saves
// one fact under that revision and returns the event that wraps it. The
// repository keeps nothing between calls: the version of the stream travels
// in the revision. The stored events live behind the [EventStore] port, and
// their payloads are encoded behind the [Codec] port. Each event holds its
// version in its stream under [StreamVersionKey]; [WithMetadata] adds what
// a save reads from its context to the metadata of the new event. A
// [StreamReader] yields the restored events of a stream from a version on,
// for a projection or a tool that needs the events rather than the
// aggregate; Load reads each stream through it.
//
// # The command handler
//
// A command handler loads the aggregate, calls exactly one command method
// of the domain, saves the one fact that method returned with the revision
// Load returned, and publishes the event Save returned. A handler that
// creates an aggregate calls Load too, as [Repository.Load] and [Revision]
// state.
//
//	order, revision, err := orders.Load(ctx, command.OrderID)
//	if err != nil {
//		return err
//	}
//
//	placed, err := order.Place(command.Total)
//	if err != nil {
//		return err
//	}
//
//	event, err := orders.Save(ctx, revision, placed)
//	if err != nil {
//		return err
//	}
//
//	return domainEvents.Publish(ctx, event)
//
// A second Save with the same revision returns [ErrConflict]: the stream is
// no longer at the version the revision holds, and the handler returns the
// conflict. The tests of a handler use the repository of
// [github.com/diurnel/foundation/es/estest.NewRepository], which fails the
// test when a fact was applied to an aggregate and not saved: one fact per
// command.
//
// # Snapshots
//
// [WithSnapshots] makes Load start from a snapshot of the aggregate that a
// [SnapshotStore] keeps, configured by [NewSnapshots], and replay only the
// events after it. A snapshot is a last-resort cache: a stream bounded by
// the business comes first, and Load drops a snapshot it cannot trust and
// replays the whole stream. The handler that [NewSnapshotter] returns
// takes a snapshot as a reaction to a saved and published event, when its
// [Policy] is satisfied: [EveryEvents], [OnTerminal] and [AnyPolicy] build
// one, and return the zero Policy, which NewSnapshotter refuses, for an
// argument that cannot work. A snapshot that cannot be taken never fails
// the publish: the error goes to a hook.
//
// # Errors
//
// Every error the package originates matches one of these, under [errors.Is]:
//
//   - [ErrConflict]: a save to a stream that another save wrote to since
//     the Load that returned the revision. An [EventStore] returns it.
//   - [ErrBrokenStream]: a stream that cannot be restored as it was saved,
//     for the causes [StreamReader.Read] lists.
//   - [ErrNoRevision]: a save given the zero [Revision].
//   - [ErrForeignRevision]: a save given a revision that a repository of
//     another aggregate name returned.
//   - [ErrPointerFact]: a save given a fact whose dynamic type is a
//     pointer.
//   - [ErrNoAggregate]: a Load or a Read given an empty aggregate ID.
//   - [ErrIncompleteRepository]: a repository that cannot work, built with
//     a missing argument or not built by [NewAggregateRepository], or a
//     create that returned a nil aggregate.
//   - [ErrIncompleteReader]: a stream reader built with a missing argument
//     or not built by [NewStreamReader].
//   - [ErrIncompleteSnapshotter]: a snapshot configuration built with a
//     missing argument, or a snapshotter given a repository without
//     snapshots or the zero Policy.
//   - [ErrUnusableSnapshot]: a snapshot that Load dropped and gave to the
//     function of WithSnapshots, before it replayed the whole stream.
//
// # Panics
//
// The package returns an error for invalid input and does not panic, with
// these exceptions: a panic of the [EventStore], the [Codec] or the
// [SnapshotStore] of a repository, of a [StreamReader] or of [Snapshots],
// or of create, the function of [WithMetadata], the state or the restore
// function of [NewSnapshots], the function given to [WithSnapshots], the
// terminal function of [OnTerminal], the onError of [NewSnapshotter], the
// Evolve of the aggregate or the EventName of a fact, reaches the caller
// as it is; this includes a port whose value embeds a nil interface, such
// as struct{ EventStore }{}, whose methods panic as any call through a nil
// interface does. The repository, the reader and NewSnapshots check that a
// port is not nil, but cannot see the nil interface inside a value that is
// not.
//
// The same holds for an event given to the handler of [NewSnapshotter]
// whose methods panic, one that embeds a nil [ddd.Event] included: the
// handler ignores a nil event and a typed nil, but cannot see the nil
// interface inside an event that is neither.
//
// The reasons for these choices, where each mistake fails, snapshots and
// the tests of a handler are in docs/es.md.
package es
