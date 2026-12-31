package estest_test

import (
	"strconv"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

func TestSnapshotStore(t *testing.T) {
	stream := ddd.NewEntity("a-1", "banking.Account")
	other := ddd.NewEntity("a-2", "banking.Account")

	at := func(streamVersion int, data string) es.StoredSnapshot {
		return es.StoredSnapshot{Name: "banking.AccountSnapshot", Data: []byte(data), Version: 1, StreamVersion: streamVersion, EventID: data}
	}

	type kept struct {
		Snapshot es.StoredSnapshot
		Found    bool
	}

	load := func(t *testing.T, store es.SnapshotStore, stream ddd.Entity) kept {
		t.Helper()

		snapshot, found, err := store.Load(t.Context(), stream)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		return kept{Snapshot: snapshot, Found: found}
	}

	save := func(t *testing.T, store es.SnapshotStore, stream ddd.Entity, snapshots ...es.StoredSnapshot) {
		t.Helper()

		for _, snapshot := range snapshots {
			if err := store.Save(t.Context(), stream, snapshot); err != nil {
				t.Fatalf("Save at stream version %d: %v", snapshot.StreamVersion, err)
			}
		}
	}

	for name, test := range map[string]struct {
		saves []es.StoredSnapshot
		want  kept
	}{
		"ES-41 a stream with no snapshot saved keeps none": {
			want: kept{},
		},
		"ES-41 a higher StreamVersion replaces the snapshot kept": {
			saves: []es.StoredSnapshot{at(2, "two"), at(5, "five")},
			want:  kept{Snapshot: at(5, "five"), Found: true},
		},
		"ES-41 a lower StreamVersion changes nothing": {
			saves: []es.StoredSnapshot{at(5, "five"), at(2, "two")},
			want:  kept{Snapshot: at(5, "five"), Found: true},
		},
		"ES-41 an equal StreamVersion changes nothing": {
			saves: []es.StoredSnapshot{at(5, "five"), at(5, "other five")},
			want:  kept{Snapshot: at(5, "five"), Found: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := estest.NewSnapshotStore()
			save(t, store, stream, test.saves...)

			if diff := cmp.Diff(test.want, load(t, store, stream)); diff != "" {
				t.Errorf("snapshot kept (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("ES-41 each stream keeps its own snapshot", func(t *testing.T) {
		store := estest.NewSnapshotStore()
		save(t, store, stream, at(5, "five"))
		save(t, store, other, at(1, "one"))

		want := []kept{{Snapshot: at(5, "five"), Found: true}, {Snapshot: at(1, "one"), Found: true}}
		got := []kept{load(t, store, stream), load(t, store, other)}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("snapshots kept per stream (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-41 a change to the data saved or loaded does not reach the snapshot kept", func(t *testing.T) {
		store := estest.NewSnapshotStore()
		saved := at(5, "five")
		save(t, store, stream, saved)
		saved.Data[0] = 'X'

		loaded := load(t, store, stream)
		loaded.Snapshot.Data[1] = 'Y'

		if diff := cmp.Diff(kept{Snapshot: at(5, "five"), Found: true}, load(t, store, stream)); diff != "" {
			t.Errorf("snapshot kept after the caller changed its data (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-41 Saves and Loads that run at once keep the snapshot with the highest StreamVersion", func(t *testing.T) {
		store := estest.NewSnapshotStore()

		var group sync.WaitGroup
		for version := 1; version <= 50; version++ {
			group.Go(func() {
				if err := store.Save(t.Context(), stream, at(version, strconv.Itoa(version))); err != nil {
					t.Errorf("Save at stream version %d: %v", version, err)
				}

				if _, _, err := store.Load(t.Context(), stream); err != nil {
					t.Errorf("Load: %v", err)
				}
			})
		}
		group.Wait()

		if diff := cmp.Diff(kept{Snapshot: at(50, "50"), Found: true}, load(t, store, stream)); diff != "" {
			t.Errorf("snapshot kept after concurrent Saves (-want +got):\n%s", diff)
		}
	})
}
