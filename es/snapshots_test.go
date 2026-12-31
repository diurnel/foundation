package es_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
	"github.com/diurnel/foundation/marshaling"
)

// orderSnapshotName is the name the codec encodes the state of an order
// under.
const orderSnapshotName = "ordering.OrderSnapshot"

// orderSnapshot is the state of an order that a snapshot keeps.
type orderSnapshot struct {
	Customer string
	Status   string
	Lines    []string
}

// snapshotOf returns the state of o.
func snapshotOf(o *order) orderSnapshot {
	return orderSnapshot{Customer: o.customer, Status: o.status, Lines: o.lines}
}

// restoreOrder rebuilds the order id from its state, with no fact applied.
func restoreOrder(id string, state orderSnapshot) *order {
	return &order{id: id, customer: state.Customer, status: state.Status, lines: state.Lines}
}

// newSnapshotCodec returns a codec that encodes the facts and the state of
// an order as JSON.
func newSnapshotCodec(t *testing.T) *marshaling.Registry {
	t.Helper()

	codec := newCodec(t)
	if _, err := marshaling.Register[orderSnapshot](codec, orderSnapshotName, marshaling.NewJSON()); err != nil {
		t.Fatalf("registering the state of an order: %v", err)
	}

	return codec
}

// errorHook records every error given to it.
type errorHook struct {
	mu     sync.Mutex
	errors []error
}

func (h *errorHook) report(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.errors = append(h.errors, err)
}

func (h *errorHook) reported() []error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]error(nil), h.errors...)
}

// snapshotFixture is a stream of orders with a store of snapshots, read
// by a repository with snapshots and by one without them.
type snapshotFixture struct {
	events    *recordingStore
	snapshots es.SnapshotStore
	codec     *marshaling.Registry
	hook      *errorHook
	orders    *es.Repository[*order, orderEvent]
	whole     *es.Repository[*order, orderEvent]
	appended  int
}

// newSnapshotFixture returns a fixture whose stream o-1 holds facts and
// whose snapshots are of version 1, kept in snapshots.
func newSnapshotFixture(t *testing.T, snapshots es.SnapshotStore, facts ...orderEvent) snapshotFixture {
	t.Helper()

	f := snapshotFixture{events: newRecordingStore(), snapshots: snapshots, codec: newSnapshotCodec(t), hook: &errorHook{}}
	appendStream(t, f.events, f.codec, "o-1", facts...)
	f.appended = len(f.events.calls())

	configured, err := es.NewSnapshots(orderSnapshotName, f.snapshots, f.codec, snapshotOf, restoreOrder, 1)
	if err != nil {
		t.Fatalf("NewSnapshots: %v", err)
	}

	f.orders, err = es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, f.events, f.codec, es.WithSnapshots[*order, orderEvent](configured, f.hook.report))
	if err != nil {
		t.Fatalf("NewAggregateRepository: %v", err)
	}

	f.whole = newOrders(t, f.events, f.codec)

	return f
}

// keep writes a snapshot of state to the store of the fixture.
func (f snapshotFixture) keep(t *testing.T, snapshot es.StoredSnapshot) {
	t.Helper()

	if err := f.snapshots.Save(t.Context(), ddd.NewEntity("o-1", orderName), snapshot); err != nil {
		t.Fatalf("saving the snapshot: %v", err)
	}
}

// encoded returns a snapshot of state at streamVersion, after the event
// eventID, of version 1 under the name of the state.
func (f snapshotFixture) encoded(t *testing.T, state orderSnapshot, streamVersion int, eventID string) es.StoredSnapshot {
	t.Helper()

	data, err := f.codec.Marshal(orderSnapshotName, state)
	if err != nil {
		t.Fatalf("encoding the snapshot: %v", err)
	}

	return es.StoredSnapshot{Name: orderSnapshotName, Data: data, Version: 1, StreamVersion: streamVersion, EventID: eventID}
}

// loaded is what a test compares of a Load.
type loaded struct {
	Err      error
	State    orderState
	Revision es.Revision[orderEvent]
}

// load loads o-1 through orders.
func load(t *testing.T, orders *es.Repository[*order, orderEvent]) loaded {
	t.Helper()

	aggregate, revision, err := orders.Load(t.Context(), "o-1")
	if err != nil {
		return loaded{Err: err, Revision: revision}
	}

	return loaded{State: stateOf(aggregate), Revision: revision}
}

// loadedOptions compares two Loads: revisions by value, errors with
// errors.Is, and an empty slice as equal to a nil one.
var loadedOptions = cmp.Options{
	cmp.Comparer(func(a, b es.Revision[orderEvent]) bool { return a == b }),
	cmp.Comparer(func(a, b error) bool { return errors.Is(a, b) || errors.Is(b, a) }),
	cmpopts.EquateEmpty(),
}

// placedWithTwoLines is a stream of four facts: placed, two lines, shipped.
var placedWithTwoLines = []orderEvent{
	orderPlaced{Customer: "c-1"},
	lineAdded{SKU: "sku-1"},
	lineAdded{SKU: "sku-2"},
	orderShipped{},
}

func TestLoadFromSnapshot(t *testing.T) {
	snapshotState := orderSnapshot{Customer: "c-snap", Status: "placed", Lines: []string{"sku-snap"}}

	t.Run("ES-30 Load restores the aggregate from the snapshot and gives Evolve only the events after it", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		kept := f.encoded(t, snapshotState, 2, "evt-2")
		f.keep(t, kept)

		got := load(t, f.orders)

		whole := load(t, f.whole)
		want := loaded{
			State: orderState{
				ID:       "o-1",
				Customer: "c-snap",
				Status:   "shipped",
				Lines:    []string{"sku-snap", "sku-2"},
				Applied:  []string{lineAdded{}.EventName(), orderShipped{}.EventName()},
			},
			Revision: whole.Revision,
		}
		if diff := cmp.Diff(want, got, loadedOptions); diff != "" {
			t.Errorf("Load from a snapshot at version 2 of 4: the state of the snapshot, the events after it, the revision of the whole stream (-want +got):\n%s", diff)
		}

		assertWroteNothing(t, f, kept)
	})

	t.Run("ES-30 a snapshot at the last version gives Evolve nothing and a Revision at its StreamVersion", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines[:2]...)
		kept := f.encoded(t, snapshotState, 2, "evt-2")
		f.keep(t, kept)

		got := load(t, f.orders)

		whole := load(t, f.whole)
		want := loaded{
			State:    orderState{ID: "o-1", Customer: "c-snap", Status: "placed", Lines: []string{"sku-snap"}},
			Revision: whole.Revision,
		}
		if diff := cmp.Diff(want, got, loadedOptions); diff != "" {
			t.Errorf("Load from a snapshot at the last version (-want +got):\n%s", diff)
		}

		assertWroteNothing(t, f, kept)

		if _, err := f.orders.Save(t.Context(), got.Revision, lineAdded{SKU: "sku-3"}); err != nil {
			t.Errorf("Save with the revision of a Load from a snapshot at the last version: %v, want nil", err)
		}
	})

	t.Run("ES-31 a snapshot of another Version is ignored and the whole stream replays, with no error reported", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		kept := f.encoded(t, snapshotState, 2, "evt-2")
		kept.Version = 2
		f.keep(t, kept)

		assertWholeReplay(t, f, 0)
	})

	t.Run("ES-42 a snapshot that cannot be read is reported and the whole stream replays", func(t *testing.T) {
		errRead := errors.New("the store of snapshots is down")
		f := newSnapshotFixture(t, failingSnapshotStore{err: errRead}, placedWithTwoLines...)

		assertWholeReplay(t, f, 1, errRead)
	})

	t.Run("ES-42 a snapshot that cannot be decoded is reported and the whole stream replays", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		kept := f.encoded(t, snapshotState, 2, "evt-2")
		kept.Data = []byte("not JSON")
		f.keep(t, kept)

		assertWholeReplay(t, f, 1)
	})

	t.Run("ES-42 a snapshot of another name is reported and the whole stream replays", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		kept := f.encoded(t, snapshotState, 2, "evt-2")
		kept.Name = orderPlaced{}.EventName()
		f.keep(t, kept)

		assertWholeReplay(t, f, 1)
	})

	t.Run("ES-42 a nil onError discards the error and the whole stream replays", func(t *testing.T) {
		codec := newSnapshotCodec(t)
		events := estest.NewEventStore()
		appendStream(t, events, codec, "o-1", placedWithTwoLines...)

		configured, err := es.NewSnapshots(orderSnapshotName, failingSnapshotStore{err: errors.New("down")}, codec, snapshotOf, restoreOrder, 1)
		if err != nil {
			t.Fatalf("NewSnapshots: %v", err)
		}

		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, events, codec, es.WithSnapshots[*order, orderEvent](configured, nil))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		if diff := cmp.Diff(load(t, newOrders(t, events, codec)), load(t, orders), loadedOptions); diff != "" {
			t.Errorf("Load with a nil onError and a snapshot that cannot be read (-want +got):\n%s", diff)
		}
	})

	t.Run("a snapshot with no stream version or no event ID is reported and the whole stream replays", func(t *testing.T) {
		for name, kept := range map[string]es.StoredSnapshot{
			"stream version 0": {Name: orderSnapshotName, Data: []byte("{}"), Version: 1, StreamVersion: 0, EventID: "evt-1"},
			"no event ID":      {Name: orderSnapshotName, Data: []byte("{}"), Version: 1, StreamVersion: 2},
		} {
			t.Run(name, func(t *testing.T) {
				f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
				f.keep(t, kept)

				assertWholeReplay(t, f, 1)
			})
		}
	})

	t.Run("a restore that returns a nil aggregate is reported as ErrUnusableSnapshot and the whole stream replays", func(t *testing.T) {
		codec := newSnapshotCodec(t)
		events := estest.NewEventStore()
		snapshots := estest.NewSnapshotStore()
		appendStream(t, events, codec, "o-1", placedWithTwoLines...)

		hook := &errorHook{}
		restore := func(string, orderSnapshot) *order { return nil }

		configured, err := es.NewSnapshots(orderSnapshotName, snapshots, codec, snapshotOf, restore, 1)
		if err != nil {
			t.Fatalf("NewSnapshots: %v", err)
		}

		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, events, codec, es.WithSnapshots[*order, orderEvent](configured, hook.report))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		f := snapshotFixture{snapshots: snapshots, codec: codec}
		f.keep(t, f.encoded(t, snapshotState, 2, "evt-2"))

		if diff := cmp.Diff(load(t, newOrders(t, events, codec)), load(t, orders), loadedOptions); diff != "" {
			t.Errorf("Load with a restore that returns nil (-want +got):\n%s", diff)
		}

		want := []error{es.ErrUnusableSnapshot}
		if diff := cmp.Diff(want, hook.reported(), loadedOptions); diff != "" {
			t.Errorf("errors reported (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-45 a snapshot whose StreamVersion holds no event is reported and the whole stream replays", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines[:3]...)
		f.keep(t, f.encoded(t, snapshotState, 4, "evt-4"))

		assertWholeReplay(t, f, 1)
	})

	t.Run("ES-45 a snapshot whose StreamVersion holds an event with another ID is reported and the whole stream replays", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		f.keep(t, f.encoded(t, snapshotState, 2, "evt-undone"))

		assertWholeReplay(t, f, 1)
	})
}

func TestLoadFromSnapshotStops(t *testing.T) {
	snapshotState := orderSnapshot{Customer: "c-snap", Status: "placed", Lines: []string{"sku-snap"}}

	t.Run("ES-42 a snapshot that decodes into a nil state is reported and the whole stream replays", func(t *testing.T) {
		codec := newSnapshotCodec(t)
		events := estest.NewEventStore()
		snapshots := estest.NewSnapshotStore()
		appendStream(t, events, codec, "o-1", placedWithTwoLines...)

		hook := &errorHook{}
		state := func(o *order) *orderSnapshot { s := snapshotOf(o); return &s }
		restore := func(id string, s *orderSnapshot) *order { return restoreOrder(id, *s) }

		configured, err := es.NewSnapshots(orderSnapshotName, snapshots, nilStateCodec{codec}, state, restore, 1)
		if err != nil {
			t.Fatalf("NewSnapshots: %v", err)
		}

		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, events, codec, es.WithSnapshots[*order, orderEvent](configured, hook.report))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		f := snapshotFixture{snapshots: snapshots, codec: codec}
		f.keep(t, f.encoded(t, snapshotState, 2, "evt-2"))

		if diff := cmp.Diff(load(t, newOrders(t, events, codec)), load(t, orders), loadedOptions); diff != "" {
			t.Errorf("Load with a snapshot that decodes into a typed nil (-want +got):\n%s", diff)
		}

		want := []bool{true}
		if diff := cmp.Diff(want, unusable(hook.reported())); diff != "" {
			t.Errorf("onError received %v; true when it matches ErrUnusableSnapshot (-want +got):\n%s", hook.reported(), diff)
		}
	})

	t.Run("ES-45 a snapshot whose event has another ID stops the read there before the whole stream replays", func(t *testing.T) {
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		f.keep(t, f.encoded(t, snapshotState, 2, "evt-undone"))

		counter := &unmarshalCounter{codec: f.codec}
		configured, err := es.NewSnapshots(orderSnapshotName, f.snapshots, counter, snapshotOf, restoreOrder, 1)
		if err != nil {
			t.Fatalf("NewSnapshots: %v", err)
		}

		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, f.events, counter, es.WithSnapshots[*order, orderEvent](configured, nil))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		load(t, orders)

		// The snapshot, the event at its StreamVersion, then the four
		// events of the whole replay.
		want := []string{
			orderSnapshotName,
			lineAdded{}.EventName(),
			orderPlaced{}.EventName(),
			lineAdded{}.EventName(),
			lineAdded{}.EventName(),
			orderShipped{}.EventName(),
		}
		if diff := cmp.Diff(want, counter.decoded()); diff != "" {
			t.Errorf("names decoded by the codec (-want +got):\n%s", diff)
		}
	})

	t.Run("a store error after the snapshot is returned by Load and not reported", func(t *testing.T) {
		errDown := errors.New("the event store is down")
		f := newSnapshotFixture(t, estest.NewSnapshotStore(), placedWithTwoLines...)
		f.keep(t, f.encoded(t, snapshotState, 2, "evt-2"))

		configured, err := es.NewSnapshots(orderSnapshotName, f.snapshots, f.codec, snapshotOf, restoreOrder, 1)
		if err != nil {
			t.Fatalf("NewSnapshots: %v", err)
		}

		failing := failingReadStore{EventStore: f.events, from: 2, err: errDown}
		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, failing, f.codec, es.WithSnapshots[*order, orderEvent](configured, f.hook.report))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		type outcome struct {
			Load     loaded
			Reported []error
		}

		want := outcome{Load: loaded{Err: errDown}}
		got := outcome{Load: load(t, orders), Reported: f.hook.reported()}
		if diff := cmp.Diff(want, got, loadedOptions); diff != "" {
			t.Errorf("Load whose read after the snapshot fails (-want +got):\n%s", diff)
		}
	})

	t.Run("a Load whose context is done while reading the snapshot returns the error of the context and reports nothing", func(t *testing.T) {
		f := newSnapshotFixture(t, contextSnapshotStore{}, placedWithTwoLines...)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		type outcome struct {
			Err      error
			Reported []error
		}

		_, _, err := f.orders.Load(ctx, "o-1")

		want := outcome{Err: context.Canceled}
		got := outcome{Err: err, Reported: f.hook.reported()}
		if diff := cmp.Diff(want, got, loadedOptions); diff != "" {
			t.Errorf("Load with a cancelled context (-want +got):\n%s", diff)
		}
	})
}

// nilStateCodec is an es.Codec that decodes every snapshot into a nil
// *orderSnapshot.
type nilStateCodec struct {
	es.Codec
}

func (c nilStateCodec) Unmarshal(name string, data []byte) (any, error) {
	if name == orderSnapshotName {
		return (*orderSnapshot)(nil), nil
	}

	return c.Codec.Unmarshal(name, data)
}

// unmarshalCounter is an es.Codec that records the name of each value it
// decodes.
type unmarshalCounter struct {
	codec es.Codec
	mu    sync.Mutex
	names []string
}

func (c *unmarshalCounter) Marshal(name string, v any) ([]byte, error) {
	return c.codec.Marshal(name, v)
}

func (c *unmarshalCounter) Unmarshal(name string, data []byte) (any, error) {
	c.mu.Lock()
	c.names = append(c.names, name)
	c.mu.Unlock()

	return c.codec.Unmarshal(name, data)
}

func (c *unmarshalCounter) decoded() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.names)
}

// failingReadStore is an es.EventStore whose Read from the version from
// yields err.
type failingReadStore struct {
	es.EventStore
	from int
	err  error
}

func (s failingReadStore) Read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[es.StoredEvent, error] {
	if from != s.from {
		return s.EventStore.Read(ctx, stream, from)
	}

	return func(yield func(es.StoredEvent, error) bool) {
		yield(es.StoredEvent{}, fmt.Errorf("reading from %d: %w", from, s.err))
	}
}

// contextSnapshotStore is an es.SnapshotStore whose Load returns the
// error of its context.
type contextSnapshotStore struct{}

func (contextSnapshotStore) Load(ctx context.Context, _ ddd.Entity) (es.StoredSnapshot, bool, error) {
	return es.StoredSnapshot{}, false, ctx.Err()
}

func (contextSnapshotStore) Save(context.Context, ddd.Entity, es.StoredSnapshot) error {
	return nil
}

func TestNewSnapshots(t *testing.T) {
	t.Run("ES-33 NewSnapshots returns ErrIncompleteSnapshotter and the zero Snapshots for every incomplete input", func(t *testing.T) {
		codec := newSnapshotCodec(t)
		store := estest.NewSnapshotStore()

		type snapshots = es.Snapshots[*order, orderSnapshot]

		for name, build := range map[string]func() (snapshots, error){
			"an empty name": func() (snapshots, error) {
				return es.NewSnapshots("", store, codec, snapshotOf, restoreOrder, 1)
			},
			"a nil store": func() (snapshots, error) {
				return es.NewSnapshots(orderSnapshotName, nil, codec, snapshotOf, restoreOrder, 1)
			},
			"a store that holds a nil pointer": func() (snapshots, error) {
				return es.NewSnapshots(orderSnapshotName, (*failingSnapshotStore)(nil), codec, snapshotOf, restoreOrder, 1)
			},
			"a nil codec": func() (snapshots, error) {
				return es.NewSnapshots(orderSnapshotName, store, nil, snapshotOf, restoreOrder, 1)
			},
			"a codec that holds a nil pointer": func() (snapshots, error) {
				return es.NewSnapshots(orderSnapshotName, store, (*countingCodec)(nil), snapshotOf, restoreOrder, 1)
			},
			"a nil state": func() (snapshots, error) {
				return es.NewSnapshots[*order, orderSnapshot](orderSnapshotName, store, codec, nil, restoreOrder, 1)
			},
			"a nil restore": func() (snapshots, error) {
				return es.NewSnapshots[*order, orderSnapshot](orderSnapshotName, store, codec, snapshotOf, nil, 1)
			},
		} {
			t.Run(name, func(t *testing.T) {
				type outcome struct {
					Err        error
					Repository error
				}

				configured, err := build()
				_, repositoryErr := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, estest.NewEventStore(), codec, es.WithSnapshots[*order, orderEvent](configured, nil))

				want := outcome{Err: es.ErrIncompleteSnapshotter, Repository: es.ErrIncompleteRepository}
				got := outcome{Err: err, Repository: repositoryErr}
				if diff := cmp.Diff(want, got, cmp.Comparer(sameError)); diff != "" {
					t.Errorf("NewSnapshots with %s: the sentinel itself, and Snapshots that WithSnapshots refuses as the zero value (-want +got):\n%s", name, diff)
				}
			})
		}
	})
}

// assertWholeReplay fails t unless a Load through the repository with
// snapshots returns what a Load of the whole stream returns, and its hook
// received reports errors, each matching ErrUnusableSnapshot and every
// error of causes.
func assertWholeReplay(t *testing.T, f snapshotFixture, reports int, causes ...error) {
	t.Helper()

	if diff := cmp.Diff(load(t, f.whole), load(t, f.orders), loadedOptions); diff != "" {
		t.Errorf("Load with a snapshot it does not use, against a Load of the whole stream (-want +got):\n%s", diff)
	}

	want := slices.Repeat([]bool{true}, reports)
	got := unusable(f.hook.reported(), causes...)
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("onError received %v; one entry per error, true when it matches ErrUnusableSnapshot and %v (-want +got):\n%s", f.hook.reported(), causes, diff)
	}
}

// unusable reports, for each error of reported, whether it matches
// ErrUnusableSnapshot and every error of causes.
func unusable(reported []error, causes ...error) []bool {
	matches := make([]bool, 0, len(reported))
	for _, err := range reported {
		matches = append(matches, allMatch(err, append([]error{es.ErrUnusableSnapshot}, causes...)))
	}

	return matches
}

// allMatch reports whether err matches every error of causes.
func allMatch(err error, causes []error) bool {
	for _, cause := range causes {
		if !errors.Is(err, cause) {
			return false
		}
	}

	return true
}

// assertWroteNothing fails t unless the fixture's stores hold no append
// and still keep the snapshot kept, and no error was reported.
func assertWroteNothing(t *testing.T, f snapshotFixture, kept es.StoredSnapshot) {
	t.Helper()

	type written struct {
		Appends  int
		Snapshot es.StoredSnapshot
		Reported []error
	}

	snapshot, _, err := f.snapshots.Load(t.Context(), ddd.NewEntity("o-1", orderName))
	if err != nil {
		t.Fatalf("loading the snapshot: %v", err)
	}

	want := written{Snapshot: kept}
	got := written{Appends: len(f.events.calls()) - f.appended, Snapshot: snapshot, Reported: f.hook.reported()}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("what Load wrote and reported (-want +got):\n%s", diff)
	}
}

// failingSnapshotStore is an es.SnapshotStore whose Load returns err.
type failingSnapshotStore struct {
	err error
}

func (s failingSnapshotStore) Load(context.Context, ddd.Entity) (es.StoredSnapshot, bool, error) {
	return es.StoredSnapshot{}, false, s.err
}

func (s failingSnapshotStore) Save(context.Context, ddd.Entity, es.StoredSnapshot) error {
	return s.err
}
