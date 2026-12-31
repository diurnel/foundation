package es

import "errors"

var (
	// ErrConflict reports an append to a stream that is no longer at the
	// version the save expected: another save wrote to it since the Load
	// that returned the revision. Nothing was written. An [EventStore]
	// returns it; the compiler cannot refuse it, since only the store knows
	// the version of the stream when the append runs.
	ErrConflict = errors.New("es: stream is not at the expected version")

	// ErrBrokenStream reports a stream that cannot be restored as it was
	// saved; [StreamReader.Read], which yields it, lists the causes, and
	// [Repository.Load] returns it. Where a lower error caused it, it wraps
	// that cause. The compiler cannot refuse it: what a store holds, and
	// what its Read returns, are known only when the program reads it.
	ErrBrokenStream = errors.New("es: stream is broken")

	// ErrNoRevision reports a save given the zero [Revision], which Load
	// returns only together with an error. Nothing was encoded or written.
	// The compiler cannot refuse it: the zero value of a struct can always
	// be written, even one whose fields are unexported.
	ErrNoRevision = errors.New("es: revision is the zero value")

	// ErrForeignRevision reports a save given a [Revision] that the Load
	// of a repository of another aggregate name returned, so the fact would
	// go into a stream of another aggregate. Nothing was encoded or written.
	// The compiler cannot refuse it: two repositories whose facts are of the
	// same type share the type of their revisions, and the aggregate name is
	// a string known only when the program runs.
	ErrForeignRevision = errors.New("es: revision belongs to another aggregate")

	// ErrPointerFact reports a save given a fact whose dynamic type is a
	// pointer. A fact is stored as a value and Load restores it as a value,
	// so a pointer saved would reach Evolve as another type than the one
	// the aggregate applied. Nothing was encoded or written. The compiler
	// cannot refuse it: the method set of a pointer holds every method of
	// the type it points to, so a *T satisfies every interface T satisfies,
	// and no constraint on the type of the facts can leave it out.
	ErrPointerFact = errors.New("es: fact is a pointer")

	// ErrNoAggregate reports a [Repository.Load] or a [StreamReader.Read]
	// given an empty aggregate ID, which identifies no aggregate. Nothing
	// was created or read. The compiler cannot refuse it: the empty string
	// is a value of type string.
	ErrNoAggregate = errors.New("es: aggregate ID is empty")

	// ErrIncompleteRepository reports a repository that cannot work: one
	// built by [NewAggregateRepository] with an empty name, a nil create, a
	// nil store, a nil codec, a nil option or an option built with a missing
	// argument, such as [WithMetadata] given a nil function or
	// [WithSnapshots] given the zero [Snapshots]; a [Repository] that
	// NewAggregateRepository did not build, such as the zero value or a nil
	// pointer; or a create that returned a nil aggregate to Load.
	// Nothing was read or written. The compiler cannot refuse it: an empty
	// string, and a nil function, interface or pointer, are values of their
	// types, and what create returns is known only when Load calls it.
	ErrIncompleteRepository = errors.New("es: repository is incomplete")

	// ErrIncompleteReader reports a stream reader that cannot work: one
	// built by [NewStreamReader] with an empty name, a nil store or a nil
	// codec, or a [StreamReader] that NewStreamReader did not build, such
	// as the zero value or a nil pointer. Nothing was read. The compiler
	// cannot refuse it: an empty string, and a nil interface or pointer,
	// are values of their types.
	ErrIncompleteReader = errors.New("es: stream reader is incomplete")

	// ErrIncompleteSnapshotter reports a snapshot configuration that
	// cannot work: one built by [NewSnapshots] with an empty name or a nil
	// store, codec, state or restore, a typed nil included; or a
	// snapshotter built by [NewSnapshotter] with a nil repository, one that
	// [NewAggregateRepository] did not build or built without
	// [WithSnapshots], or the zero [Policy]. The compiler cannot refuse it:
	// an empty string, a nil function, interface or pointer, a repository
	// built without an option and the zero value of a struct are values of
	// their types.
	ErrIncompleteSnapshotter = errors.New("es: snapshot configuration is incomplete")

	// ErrUnusableSnapshot reports a snapshot that [Repository.Load]
	// dropped: it could not be read or decoded, had another name than the
	// one given to [NewSnapshots], no StreamVersion or no EventID, decoded
	// into a nil state, made restore return a nil aggregate, or its
	// StreamVersion holds no event or an event with another ID. Load gives
	// it, wrapping the cause, to the function given to [WithSnapshots] and
	// replays the whole stream. The compiler cannot refuse it: the snapshot
	// comes from the store, and what the store holds is known only when the
	// program reads it.
	ErrUnusableSnapshot = errors.New("es: snapshot is unusable")
)
