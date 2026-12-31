package estest

import (
	"context"
	"slices"
	"sync"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
)

// NewSnapshotStore returns an [es.SnapshotStore] that keeps one snapshot
// per stream in memory, for tests. It is safe for concurrent use: Save
// compares the StreamVersion of the snapshot with the one kept and writes
// it under one lock, so the snapshot kept is always the one with the
// highest StreamVersion, and a Save of a lower or equal one changes
// nothing.
func NewSnapshotStore() es.SnapshotStore {
	return &snapshotStore{kept: keptSnapshots{}}
}

// snapshotStore is the [es.SnapshotStore] in memory. mu guards kept.
type snapshotStore struct {
	mu   sync.Mutex
	kept keptSnapshots
}

// Load returns a copy of the snapshot kept for stream and true, or false
// when none is kept.
func (s *snapshotStore) Load(_ context.Context, stream ddd.Entity) (es.StoredSnapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot, found := s.kept.of(stream)

	return snapshot, found, nil
}

// Save keeps a copy of snapshot for stream when its StreamVersion is
// higher than the one kept, or when none is kept.
func (s *snapshotStore) Save(_ context.Context, stream ddd.Entity, snapshot es.StoredSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.kept.keep(stream, snapshot)

	return nil
}

// keptSnapshots maps the identity of a stream to its snapshot. It is not
// safe for concurrent use; [snapshotStore] guards it.
type keptSnapshots map[ddd.Entity]es.StoredSnapshot

// of returns a copy of the snapshot of stream and true, or false when
// none is kept.
func (k keptSnapshots) of(stream ddd.Entity) (es.StoredSnapshot, bool) {
	snapshot, found := k[stream]

	return copied(snapshot), found
}

// keep stores a copy of snapshot for stream unless the one kept has a
// StreamVersion higher than or equal to it.
func (k keptSnapshots) keep(stream ddd.Entity, snapshot es.StoredSnapshot) {
	if kept, found := k[stream]; found && kept.StreamVersion >= snapshot.StreamVersion {
		return
	}

	k[stream] = copied(snapshot)
}

// copied returns snapshot with a copy of its data, so that neither the
// caller nor the store changes what the other holds.
func copied(snapshot es.StoredSnapshot) es.StoredSnapshot {
	snapshot.Data = slices.Clone(snapshot.Data)

	return snapshot
}
