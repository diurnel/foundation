package es_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

// countingOrder is an order that counts every call to the Evolve of any
// order the same counter was given to.
type countingOrder struct {
	*order
	evolves *atomic.Int64
}

func (o *countingOrder) Evolve(fact orderEvent) {
	o.evolves.Add(1)
	o.order.Evolve(fact)
}

func TestSave(t *testing.T) {
	t.Run("ES-03 Save wraps the fact into an event of the aggregate, encodes it, appends it expecting the version of the revision and returns that event", func(t *testing.T) {
		codec := newCodec(t)
		store := newRecordingStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"})
		orders := newOrders(t, store, codec)

		loaded, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		fact, err := loaded.addLine("sku-1")
		if err != nil {
			t.Fatalf("addLine: %v", err)
		}

		event, err := orders.Save(t.Context(), revision, fact)
		if err != nil {
			t.Fatalf("Save: %v", err)
		}

		type wrapped struct {
			Name, AggregateName, AggregateID string
			Payload                          orderEvent
		}
		wantEvent := wrapped{Name: "ordering.LineAdded", AggregateName: orderName, AggregateID: "o-1", Payload: lineAdded{SKU: "sku-1"}}
		gotEvent := wrapped{Name: event.EventName(), AggregateName: event.AggregateName(), AggregateID: event.AggregateID(), Payload: event.Payload()}
		if diff := cmp.Diff(wantEvent, gotEvent); diff != "" {
			t.Errorf("returned event (-want +got):\n%s", diff)
		}

		calls := store.calls()
		if len(calls) != 2 {
			t.Fatalf("Append was called %d times, want 2: once to fill the stream, once by Save", len(calls))
		}
		saved := calls[1]

		data, err := codec.Marshal(fact.EventName(), fact)
		if err != nil {
			t.Fatalf("encoding the fact: %v", err)
		}
		want := appendCall{
			Stream:   ddd.NewEntity("o-1", orderName),
			Expected: 1,
			Event: es.StoredEvent{
				EventRecord: ddd.EventRecord{
					ID:         event.ID(),
					Aggregate:  ddd.NewEntity("o-1", orderName),
					Metadata:   event.Metadata(),
					OccurredAt: event.OccurredAt(),
				},
				Name:    "ordering.LineAdded",
				Data:    data,
				Version: 2,
			},
		}
		if diff := cmp.Diff(want, saved, cmp.AllowUnexported(ddd.Entity{})); diff != "" {
			t.Errorf("append of Save (-want +got):\n%s", diff)
		}

		decoded, err := codec.Unmarshal(saved.Event.Name, saved.Event.Data)
		if err != nil {
			t.Fatalf("decoding the stored payload: %v", err)
		}
		if diff := cmp.Diff(&lineAdded{SKU: "sku-1"}, decoded); diff != "" {
			t.Errorf("stored payload decoded (-want +got):\n%s", diff)
		}

		reloaded, _, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load after Save: %v", err)
		}
		if diff := cmp.Diff(stateOf(loaded), stateOf(reloaded)); diff != "" {
			t.Errorf("aggregate replayed after Save against the one that applied the fact (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-04 Save calls the Evolve of no aggregate", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"}, lineAdded{SKU: "sku-1"})

		evolves := new(atomic.Int64)
		create := func(id string) *countingOrder { return &countingOrder{order: newOrder(id), evolves: evolves} }
		orders, err := es.NewAggregateRepository[*countingOrder, orderEvent](orderName, create, store, codec)
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		_, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if diff := cmp.Diff(int64(2), evolves.Load()); diff != "" {
			t.Fatalf("calls to Evolve by Load of a stream of 2 events (-want +got):\n%s", diff)
		}

		if _, err := orders.Save(t.Context(), revision, lineAdded{SKU: "sku-2"}); err != nil {
			t.Fatalf("Save: %v", err)
		}

		if diff := cmp.Diff(int64(2), evolves.Load()); diff != "" {
			t.Errorf("calls to Evolve once Save returned (-want +got):\n%s", diff)
		}
	})
}

// refusal is the outcome of a Save that must refuse its arguments: the
// error, whether an event came back, how many times the codec encoded,
// and what the store holds afterwards.
type refusal struct {
	Err      error
	Returned bool
	Encodes  int
	Appends  int
	Stored   []es.StoredEvent
}

// saveRefused saves fact under revision with orders, then reads stream
// from store.
func saveRefused(t *testing.T, orders *es.Repository[*order, orderEvent], revision es.Revision[orderEvent], fact orderEvent, store *recordingStore, codec *countingCodec, stream ddd.Entity) refusal {
	t.Helper()

	encodes, appends := codec.count(), len(store.calls())
	event, err := orders.Save(t.Context(), revision, fact)

	return refusal{
		Err:      err,
		Returned: event != nil,
		Encodes:  codec.count() - encodes,
		Appends:  len(store.calls()) - appends,
		Stored:   storedEvents(t, store, stream),
	}
}

// outcomeOptions compares the outcome of a refused or conflicting Save:
// errors with errors.Is, entities by their fields, and an empty slice as
// equal to a nil one.
var outcomeOptions = cmp.Options{
	cmp.AllowUnexported(ddd.Entity{}),
	cmpopts.EquateEmpty(),
	cmp.Comparer(func(a, b error) bool { return errors.Is(a, b) || errors.Is(b, a) }),
}

// sameError reports whether a and b are both nil, or the same error as
// errors.Is sees it with the same text, so a join or a wrap of a sentinel
// is not that sentinel.
func sameError(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return errors.Is(a, b) && a.Error() == b.Error()
}

// refused returns the refusal that Save must give with err, when stream
// held stored before the call.
func refused(err error, stored []es.StoredEvent) refusal {
	return refusal{Err: err, Stored: stored}
}

// compareRefusal compares the outcome of a refused Save with want,
// comparing errors with errors.Is.
func compareRefusal(t *testing.T, want, got refusal) {
	t.Helper()

	if diff := cmp.Diff(want, got, outcomeOptions); diff != "" {
		t.Errorf("refused Save (-want +got):\n%s", diff)
	}
}

func TestSaveRefusesWhatACallerCannotPass(t *testing.T) {
	type fixture struct {
		store  *recordingStore
		codec  *countingCodec
		orders *es.Repository[*order, orderEvent]
		stream ddd.Entity
		before []es.StoredEvent
		loaded es.Revision[orderEvent]
	}

	setup := func(t *testing.T) fixture {
		t.Helper()

		codec := &countingCodec{codec: newCodec(t)}
		store := newRecordingStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"})
		orders := newOrders(t, store, codec)

		_, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		stream := ddd.NewEntity("o-1", orderName)

		return fixture{store: store, codec: codec, orders: orders, stream: stream, before: storedEvents(t, store, stream), loaded: revision}
	}

	// foreign returns the revision of the stream o-1 that a repository of
	// another aggregate name, over the same store, returned.
	foreign := func(t *testing.T, f fixture) es.Revision[orderEvent] {
		t.Helper()

		appendStreamOf(t, f.store, f.codec, ddd.NewEntity("o-1", "shipping.Order"), orderPlaced{Customer: "c-1"})
		shipments, err := es.NewAggregateRepository[*order, orderEvent]("shipping.Order", newOrder, f.store, f.codec)
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		_, revision, err := shipments.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load from the other repository: %v", err)
		}

		return revision
	}

	t.Run("ES-05 Save returns ErrNoRevision for the zero Revision and appends nothing", func(t *testing.T) {
		f := setup(t)

		got := saveRefused(t, f.orders, es.Revision[orderEvent]{}, lineAdded{SKU: "sku-1"}, f.store, f.codec, f.stream)

		compareRefusal(t, refused(es.ErrNoRevision, f.before), got)
	})

	t.Run("ES-05 Save checks the zero Revision before a pointer fact", func(t *testing.T) {
		f := setup(t)

		got := saveRefused(t, f.orders, es.Revision[orderEvent]{}, &lineAdded{SKU: "sku-1"}, f.store, f.codec, ddd.Entity{})

		compareRefusal(t, refused(es.ErrNoRevision, nil), got)
	})

	t.Run("ES-06 Save returns ErrForeignRevision for a Revision of another aggregate name and appends nothing", func(t *testing.T) {
		f := setup(t)
		revision := foreign(t, f)
		otherStream := ddd.NewEntity("o-1", "shipping.Order")
		otherBefore := storedEvents(t, f.store, otherStream)

		got := saveRefused(t, f.orders, revision, lineAdded{SKU: "sku-1"}, f.store, f.codec, otherStream)

		compareRefusal(t, refused(es.ErrForeignRevision, otherBefore), got)
		if diff := cmp.Diff(f.before, storedEvents(t, f.store, f.stream), cmp.AllowUnexported(ddd.Entity{})); diff != "" {
			t.Errorf("stream of the order after the refused Save (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-06 Save checks the aggregate name of the Revision before a pointer fact", func(t *testing.T) {
		f := setup(t)
		revision := foreign(t, f)
		otherStream := ddd.NewEntity("o-1", "shipping.Order")
		otherBefore := storedEvents(t, f.store, otherStream)

		got := saveRefused(t, f.orders, revision, &lineAdded{SKU: "sku-1"}, f.store, f.codec, otherStream)

		compareRefusal(t, refused(es.ErrForeignRevision, otherBefore), got)
	})

	t.Run("ES-44 Save returns ErrPointerFact for a fact whose dynamic type is a pointer and appends nothing", func(t *testing.T) {
		for name, fact := range map[string]orderEvent{
			"a pointer to a fact": &lineAdded{SKU: "sku-1"},
			"a nil pointer":       (*lineAdded)(nil),
		} {
			t.Run(name, func(t *testing.T) {
				f := setup(t)

				got := saveRefused(t, f.orders, f.loaded, fact, f.store, f.codec, f.stream)

				compareRefusal(t, refused(es.ErrPointerFact, f.before), got)
			})
		}
	})
}

func TestNewAggregateRepository(t *testing.T) {
	t.Run("ES-19 NewAggregateRepository returns ErrIncompleteRepository and a nil repository for every incomplete input", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()

		for name, build := range map[string]func() (*es.Repository[*order, orderEvent], error){
			"an empty name": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent]("", newOrder, store, codec)
			},
			"a nil create": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, nil, store, codec)
			},
			"a nil store": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, nil, codec)
			},
			"a store that holds a nil pointer": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, (*recordingStore)(nil), codec)
			},
			"a nil codec": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, nil)
			},
			"a codec that holds a nil pointer": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, (*countingCodec)(nil))
			},
			"a nil Option": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, codec, nil)
			},
			"WithMetadata given a nil function": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, codec, es.WithMetadata[*order, orderEvent](nil))
			},
			"WithSnapshots given the zero Snapshots": func() (*es.Repository[*order, orderEvent], error) {
				return es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, codec, es.WithSnapshots[*order, orderEvent](es.Snapshots[*order, orderSnapshot]{}, nil))
			},
		} {
			t.Run(name, func(t *testing.T) {
				type outcome struct {
					Err        error
					Repository *es.Repository[*order, orderEvent]
				}

				orders, err := build()

				want := outcome{Err: es.ErrIncompleteRepository}
				got := outcome{Err: err, Repository: orders}
				if diff := cmp.Diff(want, got, cmp.Comparer(sameError)); diff != "" {
					t.Errorf("NewAggregateRepository with %s: the sentinel itself and a nil repository (-want +got):\n%s", name, diff)
				}
			})
		}
	})

	t.Run("ES-19 Load returns ErrIncompleteRepository when create returns a nil aggregate", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-2", orderPlaced{Customer: "c-1"}, lineAdded{SKU: "sku-1"})

		create := func(string) *order { return nil }
		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, create, store, codec)
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		type outcome struct {
			Err       error
			Aggregate *order
			Revision  es.Revision[orderEvent]
		}

		aggregate, revision, err := orders.Load(t.Context(), "o-2")

		want := outcome{Err: es.ErrIncompleteRepository}
		got := outcome{Err: err, Aggregate: aggregate, Revision: revision}
		revisions := cmp.Comparer(func(a, b es.Revision[orderEvent]) bool { return a == b })
		if diff := cmp.Diff(want, got, outcomeOptions, revisions); diff != "" {
			t.Errorf("Load with a create that returns nil (-want +got):\n%s", diff)
		}
	})
}

func TestRevision(t *testing.T) {
	t.Run("ES-08 Revision declares no exported field", func(t *testing.T) {
		typ := reflect.TypeFor[es.Revision[orderEvent]]()

		var exported []string
		for field := range typ.Fields() {
			if field.IsExported() {
				exported = append(exported, field.Name)
			}
		}

		if diff := cmp.Diff([]string(nil), exported, cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("exported fields of Revision (-want +got):\n%s", diff)
		}
		if typ.NumField() == 0 {
			t.Error("Revision declares no field at all; it carries the stream and its version in unexported fields")
		}
	})
}

// conflict is the outcome of a Save that must find the stream changed: the
// error, whether an event came back, and what the store holds afterwards.
type conflict struct {
	Err      error
	Returned bool
	Stored   []es.StoredEvent
}

// compareConflict compares the outcome of a conflicting Save with want,
// comparing errors with errors.Is.
func compareConflict(t *testing.T, want, got conflict) {
	t.Helper()

	if diff := cmp.Diff(want, got, outcomeOptions); diff != "" {
		t.Errorf("conflicting Save (-want +got):\n%s", diff)
	}
}

func TestSaveConflict(t *testing.T) {
	t.Run("ES-09 a second Save with the same Revision returns ErrConflict and appends nothing", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"})
		orders := newOrders(t, store, codec)
		stream := ddd.NewEntity("o-1", orderName)

		_, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if _, saveErr := orders.Save(t.Context(), revision, lineAdded{SKU: "sku-1"}); saveErr != nil {
			t.Fatalf("first Save: %v", saveErr)
		}
		before := storedEvents(t, store, stream)

		event, err := orders.Save(t.Context(), revision, lineAdded{SKU: "sku-2"})

		compareConflict(t, conflict{Err: es.ErrConflict, Stored: before}, conflict{Err: err, Returned: event != nil, Stored: storedEvents(t, store, stream)})
	})

	t.Run("ES-10 a Save after the stream gained an event since the Load returns ErrConflict and appends nothing", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"})
		orders := newOrders(t, store, codec)
		stream := ddd.NewEntity("o-1", orderName)

		_, stale, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		other, current, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("second Load: %v", err)
		}
		fact, err := other.addLine("sku-1")
		if err != nil {
			t.Fatalf("addLine: %v", err)
		}
		if _, saveErr := orders.Save(t.Context(), current, fact); saveErr != nil {
			t.Fatalf("Save of the other handler: %v", saveErr)
		}
		before := storedEvents(t, store, stream)

		event, err := orders.Save(t.Context(), stale, lineAdded{SKU: "sku-2"})

		compareConflict(t, conflict{Err: es.ErrConflict, Stored: before}, conflict{Err: err, Returned: event != nil, Stored: storedEvents(t, store, stream)})
	})

	t.Run("ES-11 of 50 concurrent Saves with the same Revision exactly one succeeds and every other returns ErrConflict", func(t *testing.T) {
		// A store that compares and writes in two steps passes one round
		// of 50 Saves unless two goroutines meet between the steps, which
		// is rare; rounds on distinct streams lower the odds that it
		// passes, without ruling it out.
		const savers, rounds = 50, 50

		codec := newCodec(t)
		store := estest.NewEventStore()
		orders := newOrders(t, store, codec)

		for round := range rounds {
			id := fmt.Sprintf("o-%d", round)
			appendStream(t, store, codec, id, orderPlaced{Customer: "c-1"})

			got := saveAtOnce(t, orders, id, savers)
			got.Stored = len(storedEvents(t, store, ddd.NewEntity(id, orderName)))

			want := concurrentSaves{Saved: 1, Conflicts: savers - 1, Stored: 2}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Fatalf("concurrent Saves on %s, the stream holding the placed event and the one saved (-want +got):\n%s", id, diff)
			}
		}
	})
}

// concurrentSaves is the outcome of Saves run at once with one Revision:
// how many returned nil, ErrConflict or another error, how many returned
// an event with an error, and how many events the stream holds afterwards.
type concurrentSaves struct {
	Saved, Conflicts, Others, EventsWithError, Stored int
}

// saveAtOnce loads the order id through orders, then starts savers
// goroutines that each Save a fact under that one Revision at the same
// moment. It leaves Stored for the caller, which holds the store.
func saveAtOnce(t *testing.T, orders *es.Repository[*order, orderEvent], id string, savers int) concurrentSaves {
	t.Helper()

	_, revision, err := orders.Load(t.Context(), id)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	type outcome struct {
		err      error
		returned bool
	}
	outcomes := make([]outcome, savers)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for index := range savers {
		wg.Go(func() {
			<-start
			event, saveErr := orders.Save(t.Context(), revision, lineAdded{SKU: fmt.Sprintf("sku-%d", index)})
			outcomes[index] = outcome{err: saveErr, returned: event != nil}
		})
	}
	close(start)
	wg.Wait()

	var got concurrentSaves
	for _, o := range outcomes {
		switch {
		case o.err == nil:
			got.Saved++
		case errors.Is(o.err, es.ErrConflict):
			got.Conflicts++
		default:
			got.Others++
			t.Errorf("Save: error %v, want nil or ErrConflict", o.err)
		}
		if o.err != nil && o.returned {
			got.EventsWithError++
		}
	}
	return got
}

func TestRepositoryConcurrentUse(t *testing.T) {
	t.Run("ES-16 50 goroutines that each Load and Save their own aggregate through one repository all succeed", func(t *testing.T) {
		const handlers = 50

		codec := newCodec(t)
		store := estest.NewEventStore()
		orders := newOrders(t, store, codec)

		failures := make([]error, handlers)
		start := make(chan struct{})

		var wg sync.WaitGroup
		for index := range handlers {
			wg.Go(func() {
				<-start
				failures[index] = placeOrder(t, orders, fmt.Sprintf("o-%d", index))
			})
		}
		close(start)
		wg.Wait()

		for index, err := range failures {
			if err != nil {
				t.Errorf("handler of o-%d: %v", index, err)
			}
		}

		want := make([]string, handlers)
		got := make([]string, handlers)
		for index := range handlers {
			id := fmt.Sprintf("o-%d", index)
			want[index] = id + " ordering.OrderPlaced"
			got[index] = id
			for _, event := range storedEvents(t, store, ddd.NewEntity(id, orderName)) {
				got[index] += " " + event.Name
			}
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("stored events of each order (-want +got):\n%s", diff)
		}
	})
}

// placeOrder loads the order id, places it and saves the fact, as a
// command handler does.
func placeOrder(t *testing.T, orders *es.Repository[*order, orderEvent], id string) error {
	t.Helper()

	loaded, revision, err := orders.Load(t.Context(), id)
	if err != nil {
		return fmt.Errorf("loading: %w", err)
	}

	fact, err := loaded.place("c-" + id)
	if err != nil {
		return fmt.Errorf("placing: %w", err)
	}

	if _, err := orders.Save(t.Context(), revision, fact); err != nil {
		return fmt.Errorf("saving: %w", err)
	}

	return nil
}

// metadataKey is the key of the context under which the tests of
// WithMetadata put a correlation identifier.
type metadataKey struct{}

func TestSaveMetadata(t *testing.T) {
	// saveOne saves a line added to the order o-1, whose stream holds the
	// facts given, through a repository built with options, and returns
	// the event Save returned and the stored event Save appended.
	saveOne := func(t *testing.T, ctx context.Context, stream []orderEvent, options ...es.Option[*order, orderEvent]) (ddd.Event[orderEvent], es.StoredEvent) {
		t.Helper()

		codec := newCodec(t)
		store := newRecordingStore()
		appendStream(t, store, codec, "o-1", stream...)
		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, codec, options...)
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		_, revision, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		event, err := orders.Save(ctx, revision, lineAdded{SKU: "sku-1"})
		if err != nil {
			t.Fatalf("Save: %v", err)
		}

		calls := store.calls()

		return event, calls[len(calls)-1].Event
	}

	t.Run("ES-14 the event Save returns holds the version of the revision plus 1 under StreamVersionKey, as an int", func(t *testing.T) {
		for name, test := range map[string]struct {
			stream []orderEvent
			want   any
		}{
			"an empty stream":          {stream: nil, want: 1},
			"a stream of one event":    {stream: []orderEvent{orderPlaced{Customer: "c-1"}}, want: 2},
			"a stream of three events": {stream: []orderEvent{orderPlaced{Customer: "c-1"}, lineAdded{SKU: "sku-0"}, lineAdded{SKU: "sku-2"}}, want: 4},
		} {
			t.Run(name, func(t *testing.T) {
				event, stored := saveOne(t, t.Context(), test.stream)

				if diff := cmp.Diff(test.want, event.Metadata().Get(es.StreamVersionKey)); diff != "" {
					t.Errorf("StreamVersionKey of the returned event (-want +got):\n%s", diff)
				}
				if diff := cmp.Diff(test.want, stored.Metadata.Get(es.StreamVersionKey)); diff != "" {
					t.Errorf("StreamVersionKey of the stored event (-want +got):\n%s", diff)
				}
			})
		}
	})

	t.Run("ES-15 Save gives the new event every entry WithMetadata reads from ctx beside StreamVersionKey", func(t *testing.T) {
		from := func(ctx context.Context) ddd.Metadata {
			return ddd.Metadata{"correlation": ctx.Value(metadataKey{}), "tenant": "t-1"}
		}
		ctx := context.WithValue(t.Context(), metadataKey{}, "corr-1")

		event, stored := saveOne(t, ctx, []orderEvent{orderPlaced{Customer: "c-1"}}, es.WithMetadata[*order, orderEvent](from))

		want := ddd.Metadata{"correlation": "corr-1", "tenant": "t-1", es.StreamVersionKey: 2}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("metadata of the returned event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, stored.Metadata); diff != "" {
			t.Errorf("metadata of the stored event (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-15 StreamVersionKey holds the version of the event in place of the value WithMetadata returns under it", func(t *testing.T) {
		from := func(context.Context) ddd.Metadata {
			return ddd.Metadata{es.StreamVersionKey: 99, "tenant": "t-1"}
		}

		event, _ := saveOne(t, t.Context(), []orderEvent{orderPlaced{Customer: "c-1"}}, es.WithMetadata[*order, orderEvent](from))

		want := ddd.Metadata{"tenant": "t-1", es.StreamVersionKey: 2}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("metadata of the returned event (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-15 Save reads no metadata for a Save it refuses with ErrNoRevision", func(t *testing.T) {
		reads := new(atomic.Int64)
		from := func(context.Context) ddd.Metadata {
			reads.Add(1)

			return ddd.Metadata{}
		}
		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, estest.NewEventStore(), newCodec(t), es.WithMetadata[*order, orderEvent](from))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		type outcome struct {
			Err   error
			Reads int64
		}

		_, err = orders.Save(t.Context(), es.Revision[orderEvent]{}, lineAdded{SKU: "sku-1"})

		want := outcome{Err: es.ErrNoRevision}
		got := outcome{Err: err, Reads: reads.Load()}
		if diff := cmp.Diff(want, got, outcomeOptions); diff != "" {
			t.Errorf("Save with the zero Revision and the reads of the WithMetadata function (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-15 a WithMetadata function that returns nil leaves StreamVersionKey alone in the metadata", func(t *testing.T) {
		from := func(context.Context) ddd.Metadata { return nil }

		event, stored := saveOne(t, t.Context(), []orderEvent{orderPlaced{Customer: "c-1"}}, es.WithMetadata[*order, orderEvent](from))

		want := ddd.Metadata{es.StreamVersionKey: 2}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("metadata of the returned event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, stored.Metadata); diff != "" {
			t.Errorf("metadata of the stored event (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-15 a change to the map the WithMetadata function returned, made after Save, does not reach the saved event", func(t *testing.T) {
		returned := ddd.Metadata{"tenant": "t-1"}
		from := func(context.Context) ddd.Metadata { return returned }

		event, stored := saveOne(t, t.Context(), []orderEvent{orderPlaced{Customer: "c-1"}}, es.WithMetadata[*order, orderEvent](from))
		returned.Set("tenant", "t-2")
		returned.Set("added", "later")

		want := ddd.Metadata{"tenant": "t-1", es.StreamVersionKey: 2}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("metadata of the returned event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, stored.Metadata); diff != "" {
			t.Errorf("metadata of the stored event (-want +got):\n%s", diff)
		}
	})
}
