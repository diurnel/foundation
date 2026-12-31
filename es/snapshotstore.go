package es

import (
	"context"

	"github.com/diurnel/foundation/ddd"
)

// SnapshotStore keeps one snapshot per stream: the state of an aggregate
// at a version of its stream, so that [Repository.Load] can start from it
// instead of replaying the whole stream. A stream is identified by a
// [ddd.Entity], as in an [EventStore]. An adapter for a database
// implements it. An implementation must be safe for concurrent use: one
// repository serves every request.
type SnapshotStore interface {
	// Load returns the snapshot kept for stream and true, or the zero
	// StoredSnapshot and false when none is kept.
	Load(ctx context.Context, stream ddd.Entity) (StoredSnapshot, bool, error)
	// Save keeps snapshot for stream when its StreamVersion is higher
	// than the one of the snapshot kept, or when none is kept. A snapshot
	// whose StreamVersion is lower than or equal to the one kept changes
	// nothing, and is no error, so the snapshot kept is always the one
	// with the highest StreamVersion.
	Save(ctx context.Context, stream ddd.Entity, snapshot StoredSnapshot) error
}

// StoredSnapshot is what a [SnapshotStore] keeps of one snapshot.
type StoredSnapshot struct {
	// Name is the name the [Codec] encoded the state under.
	Name string
	// Data is the state as the Codec encoded it.
	Data []byte
	// Version is the version of the shape of the state: a snapshot of
	// another Version than the one given to [NewSnapshots] is ignored.
	Version int
	// StreamVersion is the version of the stream the state was taken at:
	// the state holds every event of the stream up to it.
	StreamVersion int
	// EventID is the ID of the event at StreamVersion, so that Load can
	// see that the stream still holds that event there.
	EventID string
}
