package es_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

// readCounter is an es.EventStore that counts each call to Read.
type readCounter struct {
	es.EventStore
	reads atomic.Int64
}

func (s *readCounter) Read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[es.StoredEvent, error] {
	s.reads.Add(1)

	return s.EventStore.Read(ctx, stream, from)
}

// snapshotterFixture is a repository of orders with snapshots, over an
// event store that counts its reads and a store of snapshots.
type snapshotterFixture struct {
	events    *readCounter
	snapshots es.SnapshotStore
	orders    *es.Repository[*order, orderEvent]
	hook      *errorHook
}

// newSnapshotterFixture returns a fixture over events and snapshots whose
// snapshots, of version 1, are encoded by stateCodec; the facts are
// encoded by the codec of newSnapshotCodec.
func newSnapshotterFixture(t *testing.T, events es.EventStore, snapshots es.SnapshotStore, stateCodec es.Codec) snapshotterFixture {
	t.Helper()

	f := snapshotterFixture{events: &readCounter{EventStore: events}, snapshots: snapshots, hook: &errorHook{}}

	configured, err := es.NewSnapshots(orderSnapshotName, snapshots, stateCodec, snapshotOf, restoreOrder, 1)
	if err != nil {
		t.Fatalf("NewSnapshots: %v", err)
	}

	f.orders, err = es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, f.events, newSnapshotCodec(t), es.WithSnapshots[*order, orderEvent](configured, nil))
	if err != nil {
		t.Fatalf("NewAggregateRepository: %v", err)
	}

	return f
}

// snapshotter returns the snapshotter of the fixture with policy, whose
// errors reach the hook of the fixture.
func (f snapshotterFixture) snapshotter(t *testing.T, policy es.Policy[orderEvent]) ddd.EventHandler[orderEvent] {
	t.Helper()

	handler, err := es.NewSnapshotter(f.orders, policy, f.hook.report)
	if err != nil {
		t.Fatalf("NewSnapshotter: %v", err)
	}

	return handler
}

// kept returns the snapshot the store of the fixture keeps for o-1.
func (f snapshotterFixture) kept(t *testing.T) (es.StoredSnapshot, bool) {
	t.Helper()

	snapshot, found, err := f.snapshots.Load(t.Context(), ddd.NewEntity("o-1", orderName))
	if err != nil {
		t.Fatalf("reading the snapshot: %v", err)
	}

	return snapshot, found
}

// streamOf returns a stream of n facts of an order, whose last one is
// last: placed first, then lines.
func streamOf(n int, last orderEvent) []orderEvent {
	facts := []orderEvent{orderPlaced{Customer: "c-1"}}
	for len(facts) < n-1 {
		facts = append(facts, lineAdded{SKU: "sku-1"})
	}

	return append(facts, last)
}

// published returns the event of o-1 that carries fact and holds metadata,
// as the event Save returns does.
func published(t *testing.T, fact orderEvent, metadata ddd.Metadata) ddd.Event[orderEvent] {
	t.Helper()

	event, err := ddd.NewAggregateEvent(ddd.NewEntity("o-1", orderName), fact, metadata)
	if err != nil {
		t.Fatalf("building the event: %v", err)
	}

	return event
}

// atVersion is the metadata of the event saved at version.
func atVersion(version int) ddd.Metadata {
	return ddd.Metadata{es.StreamVersionKey: version}
}

// isShipped is the terminal function of the tests: shipping closes the
// life of an order.
func isShipped(fact orderEvent) bool {
	_, ok := fact.(orderShipped)

	return ok
}

// wantSnapshot returns the snapshot of the whole stream of o-1 in events,
// at its last version n, after the event evt-n.
func wantSnapshot(t *testing.T, events es.EventStore, n int) es.StoredSnapshot {
	t.Helper()

	codec := newSnapshotCodec(t)

	aggregate, _, err := newOrders(t, events, codec).Load(t.Context(), "o-1")
	if err != nil {
		t.Fatalf("Load of the whole stream: %v", err)
	}

	data, err := codec.Marshal(orderSnapshotName, snapshotOf(aggregate))
	if err != nil {
		t.Fatalf("encoding the snapshot: %v", err)
	}

	return es.StoredSnapshot{Name: orderSnapshotName, Data: data, Version: 1, StreamVersion: n, EventID: fmt.Sprintf("evt-%d", n)}
}

// handled is what a test compares of a HandleEvent.
type handled struct {
	Err      error
	Snapshot es.StoredSnapshot
	Found    bool
	Reads    int64
	Reported []error
}

// policyCase is a case of TestSnapshotterPolicy: an event of fact saved
// at version, as the last event of its stream, judged by policy.
type policyCase struct {
	name     string
	policy   es.Policy[orderEvent]
	version  int
	fact     orderEvent
	metadata ddd.Metadata
	want     bool
}

// testName is the name of the subtest of c: a policy not satisfied also
// proves ES-38.
func (c policyCase) testName() string {
	if c.want {
		return c.name
	}

	return c.name + ", and ES-38 nothing is loaded or written"
}

// eventMetadata is the metadata of the event of c: its own, or the one of
// the event saved at its version.
func (c policyCase) eventMetadata() ddd.Metadata {
	if c.metadata == nil {
		return atVersion(c.version)
	}

	return c.metadata
}

func TestSnapshotterPolicy(t *testing.T) {
	everyThree := es.EveryEvents[orderEvent](3)
	terminal := es.OnTerminal(isShipped)
	either := es.AnyPolicy(terminal, everyThree)

	tests := []policyCase{
		{name: "ES-40 EveryEvents(3) is satisfied when the stream reaches n", policy: everyThree, version: 3, fact: lineAdded{SKU: "sku-1"}, want: true},
		{name: "ES-40 EveryEvents(3) is satisfied exactly on a multiple of n", policy: everyThree, version: 6, fact: lineAdded{SKU: "sku-1"}, want: true},
		{name: "ES-40 EveryEvents(3) is not satisfied below n", policy: everyThree, version: 2, fact: lineAdded{SKU: "sku-1"}},
		{name: "ES-40 EveryEvents(3) is not satisfied between multiples of n", policy: everyThree, version: 4, fact: lineAdded{SKU: "sku-1"}},
		{name: "ES-40 EveryEvents(3) is not satisfied by an event with no StreamVersionKey", policy: everyThree, version: 3, fact: lineAdded{SKU: "sku-1"}, metadata: ddd.Metadata{}},
		{name: "ES-40 EveryEvents(3) is not satisfied by a float64 under StreamVersionKey", policy: everyThree, version: 3, fact: lineAdded{SKU: "sku-1"}, metadata: ddd.Metadata{es.StreamVersionKey: float64(3)}},
		{name: "ES-40 EveryEvents(3) is not satisfied by a string under StreamVersionKey", policy: everyThree, version: 3, fact: lineAdded{SKU: "sku-1"}, metadata: ddd.Metadata{es.StreamVersionKey: "3"}},
		{name: "ES-40 OnTerminal is satisfied by a terminal fact", policy: terminal, version: 4, fact: orderShipped{}, want: true},
		{name: "ES-40 OnTerminal is not satisfied by a fact that is not terminal", policy: terminal, version: 3, fact: lineAdded{SKU: "sku-1"}},
		{name: "ES-40 AnyPolicy is satisfied when the terminal policy is", policy: either, version: 4, fact: orderShipped{}, want: true},
		{name: "ES-40 AnyPolicy is satisfied when the periodic policy is", policy: either, version: 3, fact: lineAdded{SKU: "sku-1"}, want: true},
		{name: "ES-40 AnyPolicy is not satisfied when neither policy is", policy: either, version: 2, fact: lineAdded{SKU: "sku-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.testName(), func(t *testing.T) {
			events := estest.NewEventStore()
			appendStream(t, events, newCodec(t), "o-1", streamOf(tt.version, tt.fact)...)
			f := newSnapshotterFixture(t, events, estest.NewSnapshotStore(), newSnapshotCodec(t))

			err := f.snapshotter(t, tt.policy).HandleEvent(t.Context(), published(t, tt.fact, tt.eventMetadata()))
			snapshot, found := f.kept(t)

			got := handled{Err: err, Snapshot: snapshot, Found: found, Reads: f.events.reads.Load(), Reported: f.hook.reported()}

			want := handled{}
			if tt.want {
				// A satisfied policy loads, so its reads are not compared.
				want = handled{Snapshot: wantSnapshot(t, events, tt.version), Found: true, Reads: got.Reads}
			}

			if diff := cmp.Diff(want, got, cmpopts.EquateEmpty(), cmpopts.EquateErrors()); diff != "" {
				t.Errorf("HandleEvent at version %d (-want +got):\n%s", tt.version, diff)
			}
		})
	}
}

// saveAndHandle loads o-1 through orders, saves fact under its Revision
// and gives the saved event to handler, as a command and the publish after
// it do, and returns the saved event.
func saveAndHandle(t *testing.T, orders *es.Repository[*order, orderEvent], handler ddd.EventHandler[orderEvent], fact orderEvent) ddd.Event[orderEvent] {
	t.Helper()

	_, revision, err := orders.Load(t.Context(), "o-1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	saved, err := orders.Save(t.Context(), revision, fact)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := handler.HandleEvent(t.Context(), saved); err != nil {
		t.Fatalf("HandleEvent: %v", err)
	}

	return saved
}

func TestSnapshotterWritesWhatIsStored(t *testing.T) {
	t.Run("ES-39 the snapshot holds the version Load returned and the ID of the event stored there, not of the event published", func(t *testing.T) {
		events := estest.NewEventStore()
		appendStream(t, events, newCodec(t), "o-1", streamOf(4, orderShipped{})...)
		f := newSnapshotterFixture(t, events, estest.NewSnapshotStore(), newSnapshotCodec(t))

		err := f.snapshotter(t, es.EveryEvents[orderEvent](3)).HandleEvent(t.Context(), published(t, lineAdded{SKU: "sku-1"}, atVersion(3)))
		snapshot, found := f.kept(t)

		want := handled{Snapshot: wantSnapshot(t, events, 4), Found: true}
		got := handled{Err: err, Snapshot: snapshot, Found: found, Reported: f.hook.reported()}
		if diff := cmp.Diff(want, got, cmpopts.EquateEmpty(), cmpopts.EquateErrors()); diff != "" {
			t.Errorf("HandleEvent of version 3 in a stream of 4 (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-39 the snapshot of the event Save returned is one the next Load starts from", func(t *testing.T) {
		snapshots := estest.NewSnapshotStore()
		f := newSnapshotterFixture(t, estest.NewEventStore(), snapshots, newSnapshotCodec(t))
		handler := f.snapshotter(t, es.EveryEvents[orderEvent](3))

		var last ddd.Event[orderEvent]
		for _, fact := range streamOf(3, lineAdded{SKU: "sku-2"}) {
			last = saveAndHandle(t, f.orders, handler, fact)
		}

		type outcome struct {
			StreamVersion int
			EventID       string
			Found         bool
			Load          loaded
			Reported      []error
		}

		snapshot, found := f.kept(t)
		want := outcome{StreamVersion: 3, EventID: last.ID(), Found: true, Load: load(t, newOrders(t, f.events, newSnapshotCodec(t)))}
		// The Load that starts from the snapshot at the last version gives
		// Evolve no fact, so the order records none applied.
		want.Load.State.Applied = nil
		got := outcome{StreamVersion: snapshot.StreamVersion, EventID: snapshot.EventID, Found: found, Load: load(t, f.orders), Reported: f.hook.reported()}
		if diff := cmp.Diff(want, got, loadedOptions); diff != "" {
			t.Errorf("snapshot after three Saves, and the Load that starts from it (-want +got):\n%s", diff)
		}
	})
}

// replacingStore is an es.EventStore whose every Read after the first
// yields, at version, an event with another ID, as a stream does after the
// event there was undone and another appended in its place.
type replacingStore struct {
	es.EventStore
	version int
	reads   atomic.Int64
}

func (s *replacingStore) Read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[es.StoredEvent, error] {
	events := s.EventStore.Read(ctx, stream, from)
	if s.reads.Add(1) == 1 {
		return events
	}

	return func(yield func(es.StoredEvent, error) bool) {
		for event, err := range events {
			if !yield(s.replaced(event), err) {
				return
			}
		}
	}
}

func (s *replacingStore) replaced(event es.StoredEvent) es.StoredEvent {
	if event.Version == s.version {
		event.ID = "evt-replaced"
	}

	return event
}

// nilEvent is a ddd.Event whose methods panic: a typed nil pointer.
type nilEvent struct {
	ddd.Event[orderEvent]
}

func TestSnapshotterIgnoresWhatIsNotItsEvent(t *testing.T) {
	tests := []struct {
		name  string
		event func(t *testing.T) ddd.Event[orderEvent]
	}{
		{"ES-38 a nil event", func(*testing.T) ddd.Event[orderEvent] { return nil }},
		{"ES-38 a typed nil event", func(*testing.T) ddd.Event[orderEvent] { return (*nilEvent)(nil) }},
		{"ES-38 an event of an aggregate of another name", func(t *testing.T) ddd.Event[orderEvent] {
			t.Helper()

			event, err := ddd.NewAggregateEvent[orderEvent](ddd.NewEntity("o-1", "billing.Invoice"), orderShipped{}, atVersion(3))
			if err != nil {
				t.Fatalf("building the event: %v", err)
			}

			return event
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name+" is ignored: nothing is loaded or written", func(t *testing.T) {
			events := estest.NewEventStore()
			appendStream(t, events, newCodec(t), "o-1", streamOf(3, orderShipped{})...)
			f := newSnapshotterFixture(t, events, estest.NewSnapshotStore(), newSnapshotCodec(t))

			err := f.snapshotter(t, es.AnyPolicy(es.EveryEvents[orderEvent](1), es.OnTerminal(isShipped))).HandleEvent(t.Context(), tt.event(t))
			snapshot, found := f.kept(t)

			got := handled{Err: err, Snapshot: snapshot, Found: found, Reads: f.events.reads.Load(), Reported: f.hook.reported()}
			if diff := cmp.Diff(handled{}, got, cmpopts.EquateEmpty(), cmpopts.EquateErrors()); diff != "" {
				t.Errorf("HandleEvent (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSnapshotterTakesTheEventIDFromTheLoad(t *testing.T) {
	t.Run("ES-39 the snapshot carries the ID of the event the state was built from, though a later read finds another event there", func(t *testing.T) {
		events := estest.NewEventStore()
		appendStream(t, events, newCodec(t), "o-1", streamOf(3, lineAdded{SKU: "sku-1"})...)
		f := newSnapshotterFixture(t, &replacingStore{EventStore: events, version: 3}, estest.NewSnapshotStore(), newSnapshotCodec(t))

		err := f.snapshotter(t, es.EveryEvents[orderEvent](3)).HandleEvent(t.Context(), published(t, lineAdded{SKU: "sku-1"}, atVersion(3)))
		snapshot, found := f.kept(t)

		want := handled{Snapshot: wantSnapshot(t, events, 3), Found: true}
		got := handled{Err: err, Snapshot: snapshot, Found: found, Reported: f.hook.reported()}
		if diff := cmp.Diff(want, got, cmpopts.EquateEmpty(), cmpopts.EquateErrors()); diff != "" {
			t.Errorf("HandleEvent over a stream whose event 3 is replaced after the first read (-want +got):\n%s", diff)
		}
	})
}

func TestSnapshotterReportsFailures(t *testing.T) {
	errRead := errors.New("read refused")
	errDown := errors.New("snapshot store down")

	tests := []struct {
		name      string
		events    func(t *testing.T) es.EventStore
		snapshots es.SnapshotStore
		noState   bool
		cause     error
	}{
		{
			name: "ES-32 a Load that fails",
			events: func(t *testing.T) es.EventStore {
				t.Helper()
				events := estest.NewEventStore()
				appendStream(t, events, newCodec(t), "o-1", streamOf(3, lineAdded{SKU: "sku-1"})...)
				return failingReadStore{EventStore: events, from: 1, err: errRead}
			},
			snapshots: estest.NewSnapshotStore(),
			cause:     errRead,
		},
		{
			name: "ES-32 a state the codec cannot encode",
			events: func(t *testing.T) es.EventStore {
				t.Helper()
				events := estest.NewEventStore()
				appendStream(t, events, newCodec(t), "o-1", streamOf(3, lineAdded{SKU: "sku-1"})...)
				return events
			},
			snapshots: estest.NewSnapshotStore(),
			noState:   true,
		},
		{
			name: "ES-32 a write that fails",
			events: func(t *testing.T) es.EventStore {
				t.Helper()
				events := estest.NewEventStore()
				appendStream(t, events, newCodec(t), "o-1", streamOf(3, lineAdded{SKU: "sku-1"})...)
				return events
			},
			snapshots: failingSnapshotStore{err: errDown},
			cause:     errDown,
		},
		{
			name: "ES-34 a broken stream",
			events: func(*testing.T) es.EventStore {
				placed := row(1, orderPlaced{}.EventName(), `{"Customer":"c-1"}`)
				line := row(3, lineAdded{}.EventName(), `{"SKU":"sku-1"}`)
				return &rowsStore{rows: []es.StoredEvent{placed, line}}
			},
			snapshots: estest.NewSnapshotStore(),
			cause:     es.ErrBrokenStream,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" reaches onError and HandleEvent returns nil", func(t *testing.T) {
			var stateCodec es.Codec = newSnapshotCodec(t)
			if tt.noState {
				stateCodec = newCodec(t)
			}

			f := newSnapshotterFixture(t, tt.events(t), tt.snapshots, stateCodec)

			err := f.snapshotter(t, es.EveryEvents[orderEvent](3)).HandleEvent(t.Context(), published(t, lineAdded{SKU: "sku-1"}, atVersion(3)))

			type outcome struct {
				Err      error
				Reported int
				Matches  bool
			}

			reported := f.hook.reported()
			want := outcome{Reported: 1, Matches: true}
			got := outcome{Err: err, Reported: len(reported), Matches: len(reported) == 1 && reported[0] != nil && (tt.cause == nil || errors.Is(reported[0], tt.cause))}
			if diff := cmp.Diff(want, got, cmpopts.EquateErrors()); diff != "" {
				t.Errorf("HandleEvent: onError received %v, want one error matching %v (-want +got):\n%s", reported, tt.cause, diff)
			}
		})
	}

	t.Run("ES-32 a nil onError discards the error and HandleEvent returns nil", func(t *testing.T) {
		events := estest.NewEventStore()
		appendStream(t, events, newCodec(t), "o-1", streamOf(3, lineAdded{SKU: "sku-1"})...)
		f := newSnapshotterFixture(t, events, failingSnapshotStore{err: errDown}, newSnapshotCodec(t))

		handler, err := es.NewSnapshotter(f.orders, es.EveryEvents[orderEvent](3), nil)
		if err != nil {
			t.Fatalf("NewSnapshotter: %v", err)
		}

		if diff := cmp.Diff(nil, handler.HandleEvent(t.Context(), published(t, lineAdded{SKU: "sku-1"}, atVersion(3))), cmpopts.EquateErrors()); diff != "" {
			t.Errorf("HandleEvent with a nil onError (-want +got):\n%s", diff)
		}
	})
}

func TestNewSnapshotter(t *testing.T) {
	codec := newSnapshotCodec(t)
	complete := newSnapshotterFixture(t, estest.NewEventStore(), estest.NewSnapshotStore(), codec).orders
	everyThree := es.EveryEvents[orderEvent](3)

	tests := []struct {
		name       string
		repository *es.Repository[*order, orderEvent]
		policy     es.Policy[orderEvent]
	}{
		{"ES-33 a nil repository", nil, everyThree},
		{"ES-33 a Repository that NewAggregateRepository did not build", &es.Repository[*order, orderEvent]{}, everyThree},
		{"ES-43 a repository built without WithSnapshots", newOrders(t, estest.NewEventStore(), codec), everyThree},
		{"ES-33 the zero Policy", complete, es.Policy[orderEvent]{}},
		{"ES-47 EveryEvents(0)", complete, es.EveryEvents[orderEvent](0)},
		{"ES-47 EveryEvents(-1)", complete, es.EveryEvents[orderEvent](-1)},
		{"ES-47 OnTerminal(nil)", complete, es.OnTerminal[orderEvent](nil)},
		{"ES-47 AnyPolicy with no policy", complete, es.AnyPolicy[orderEvent]()},
		{"ES-47 AnyPolicy with the zero Policy", complete, es.AnyPolicy(everyThree, es.Policy[orderEvent]{})},
		{"ES-47 AnyPolicy with EveryEvents(0)", complete, es.AnyPolicy(es.EveryEvents[orderEvent](0), es.OnTerminal(isShipped))},
		{"ES-47 AnyPolicy with OnTerminal(nil)", complete, es.AnyPolicy(everyThree, es.OnTerminal[orderEvent](nil))},
		{"ES-47 AnyPolicy with an AnyPolicy of no policy", complete, es.AnyPolicy(everyThree, es.AnyPolicy[orderEvent]())},
	}

	for _, tt := range tests {
		t.Run(tt.name+" returns ErrIncompleteSnapshotter and a nil handler", func(t *testing.T) {
			type outcome struct {
				Err    error
				Absent bool
			}

			handler, err := es.NewSnapshotter(tt.repository, tt.policy, nil)

			want := outcome{Err: es.ErrIncompleteSnapshotter, Absent: true}
			got := outcome{Err: err, Absent: handler == nil}
			if diff := cmp.Diff(want, got, cmp.Comparer(sameError)); diff != "" {
				t.Errorf("NewSnapshotter with %s (-want +got):\n%s", tt.name, diff)
			}
		})
	}

	t.Run("ES-33 a repository with WithSnapshots and a policy built by a constructor give a handler and no error", func(t *testing.T) {
		handler, err := es.NewSnapshotter(complete, es.AnyPolicy(everyThree, es.OnTerminal(isShipped)), nil)
		if err != nil || handler == nil {
			t.Errorf("NewSnapshotter: handler %v, error %v; want a handler and no error", handler, err)
		}
	})
}
