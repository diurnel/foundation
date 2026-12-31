package es_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

// These tests pinned, against the code copied from the first product, the
// behaviour that the redesign of es keeps. They now run against the new
// API: the version that the copied aggregate kept is carried by the
// Revision, and a Save with it proves the version.

// TestLoadReplaysStoredEventsInStreamOrder pins that loading an aggregate
// gives it each stored event of its stream, in stream order, and returns
// it at the version of the last event.
func TestLoadReplaysStoredEventsInStreamOrder(t *testing.T) {
	t.Run("ES-01 Load gives each stored fact to Evolve in stream order and returns a revision at the version of the last event", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-1",
			orderPlaced{Customer: "c-1"},
			lineAdded{SKU: "sku-1"},
			lineAdded{SKU: "sku-2"},
			orderShipped{},
		)
		orders := newOrders(t, store, codec)

		got, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		want := orderState{
			ID:       "o-1",
			Customer: "c-1",
			Status:   "shipped",
			Lines:    []string{"sku-1", "sku-2"},
			Applied:  []string{"ordering.OrderPlaced", "ordering.LineAdded", "ordering.LineAdded", "ordering.OrderShipped"},
		}
		if diff := cmp.Diff(want, stateOf(got)); diff != "" {
			t.Errorf("loaded aggregate (-want +got):\n%s", diff)
		}

		saved, err := orders.Save(t.Context(), revision, lineAdded{SKU: "sku-3"})
		if err != nil {
			t.Fatalf("Save with the revision of a stream at version 4: %v", err)
		}
		if diff := cmp.Diff(any(5), saved.Metadata().Get(es.StreamVersionKey)); diff != "" {
			t.Errorf("stream version of the event saved after version 4 (-want +got):\n%s", diff)
		}
	})
}

// TestLoadOfAnEmptyStreamReturnsTheNewAggregate pins that loading an
// aggregate whose stream holds no event returns it as freshly built, at
// version 0.
func TestLoadOfAnEmptyStreamReturnsTheNewAggregate(t *testing.T) {
	t.Run("ES-02 Load of an empty stream returns the aggregate as create builds it and a non-zero revision at version 0", func(t *testing.T) {
		codec := newCodec(t)
		orders := newOrders(t, estest.NewEventStore(), codec)

		got, revision, err := orders.Load(t.Context(), "o-new")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		want := orderState{ID: "o-new"}
		if diff := cmp.Diff(want, stateOf(got)); diff != "" {
			t.Errorf("loaded aggregate (-want +got):\n%s", diff)
		}

		if revision == (es.Revision[orderEvent]{}) {
			t.Error("Load returned the zero Revision for an empty stream, want a non-zero one")
		}

		placed, err := got.place("c-1")
		if err != nil {
			t.Fatalf("place: %v", err)
		}

		saved, err := orders.Save(t.Context(), revision, placed)
		if err != nil {
			t.Fatalf("Save with the revision of an empty stream: %v", err)
		}
		if diff := cmp.Diff(any(1), saved.Metadata().Get(es.StreamVersionKey)); diff != "" {
			t.Errorf("stream version of the first event saved (-want +got):\n%s", diff)
		}
	})
}
