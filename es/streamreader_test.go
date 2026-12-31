package es_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
	"github.com/diurnel/foundation/marshaling"
)

// rowsStore is an es.EventStore whose Read yields rows as they are, so a
// test can hand Load a stream no repository would write. nilSequence makes
// Read return a nil sequence, and a non-nil fail is yielded after rows.
// It counts the calls to Read and refuses every Append.
type rowsStore struct {
	rows        []es.StoredEvent
	nilSequence bool
	fail        error
	reads       atomic.Int64
}

func (s *rowsStore) Append(context.Context, ddd.Entity, int, es.StoredEvent) error {
	return errors.New("rowsStore: append refused")
}

func (s *rowsStore) Read(context.Context, ddd.Entity, int) iter.Seq2[es.StoredEvent, error] {
	s.reads.Add(1)
	if s.nilSequence {
		return nil
	}

	return func(yield func(es.StoredEvent, error) bool) {
		for _, row := range s.rows {
			if !yield(row, nil) {
				return
			}
		}
		if s.fail != nil {
			yield(es.StoredEvent{}, s.fail)
		}
	}
}

// fixedCodec is an es.Codec whose Unmarshal returns value, whatever the
// name and the data.
type fixedCodec struct {
	value any
}

func (c fixedCodec) Marshal(string, any) ([]byte, error) { return []byte("{}"), nil }

func (c fixedCodec) Unmarshal(string, []byte) (any, error) { return c.value, nil }

// typeRecordingOrder is an order that records the dynamic type of each
// fact its Evolve receives, and counts the facts that are pointers.
type typeRecordingOrder struct {
	*order
	types    []string
	pointers int
}

func (o *typeRecordingOrder) Evolve(fact orderEvent) {
	o.types = append(o.types, fmt.Sprintf("%T", fact))
	if reflect.ValueOf(fact).Kind() == reflect.Pointer {
		o.pointers++
	}
	o.order.Evolve(fact)
}

// row returns a stored event of the order o-1 at version, named name,
// holding data.
func row(version int, name string, data string) es.StoredEvent {
	return es.StoredEvent{
		EventRecord: ddd.EventRecord{
			ID:         fmt.Sprintf("evt-%d", version),
			Aggregate:  ddd.NewEntity("o-1", orderName),
			OccurredAt: time.Date(2026, time.March, 4, 10, version, 0, 0, time.UTC),
		},
		Name:    name,
		Data:    []byte(data),
		Version: version,
	}
}

func TestLoadRestoresEachStoredEventWhole(t *testing.T) {
	t.Run("ES-12 a Codec whose Unmarshal returns a pointer gives Evolve the fact as a value of E", func(t *testing.T) {
		codec := newCodec(t)
		store := estest.NewEventStore()
		appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"}, lineAdded{SKU: "sku-1"})

		decoded, err := codec.Unmarshal(orderPlaced{}.EventName(), []byte(`{"Customer":"c-1"}`))
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if _, ok := decoded.(*orderPlaced); !ok {
			t.Fatalf("the marshaling registry decoded %T, want *orderPlaced: the test no longer proves a pointer is dereferenced", decoded)
		}

		create := func(id string) *typeRecordingOrder { return &typeRecordingOrder{order: newOrder(id)} }
		orders, err := es.NewAggregateRepository[*typeRecordingOrder, orderEvent](orderName, create, store, codec)
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		got, _, err := orders.Load(t.Context(), "o-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		want := []string{"es_test.orderPlaced", "es_test.lineAdded"}
		if diff := cmp.Diff(want, got.types); diff != "" {
			t.Errorf("dynamic types of the facts given to Evolve (-want +got):\n%s", diff)
		}
		if got.pointers != 0 {
			t.Errorf("Evolve received %d facts that are pointers, want 0", got.pointers)
		}
	})
}

func TestLoadRefusesABrokenStream(t *testing.T) {
	placedData := `{"Customer":"c-1"}`
	lineData := `{"SKU":"sku-1"}`
	placedName := orderPlaced{}.EventName()
	lineName := lineAdded{}.EventName()

	noID := row(1, placedName, placedData)
	noID.ID = ""

	cases := []struct {
		name  string
		store *rowsStore
		codec es.Codec
		cause error
	}{
		{
			name:  "ES-20 a version gap",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), row(3, lineName, lineData)}},
		},
		{
			name:  "ES-20 versions out of order",
			store: &rowsStore{rows: []es.StoredEvent{row(2, lineName, lineData), row(1, placedName, placedData)}},
		},
		{
			name:  "ES-20 a first version other than 1",
			store: &rowsStore{rows: []es.StoredEvent{row(0, placedName, placedData)}},
		},
		{
			name:  "ES-20 a payload that does not decode",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, `{"Customer":`)}},
		},
		{
			name:  "ES-20 a decoded payload that is not an E",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData)}},
			codec: fixedCodec{value: "ordering.OrderPlaced"},
		},
		{
			name:  "ES-20 a decoded nil pointer",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData)}},
			codec: fixedCodec{value: (*orderPlaced)(nil)},
		},
		{
			name:  "ES-20 a decoded pointer to a pointer to a fact",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData)}},
			codec: fixedCodec{value: func() any { placed := &orderPlaced{Customer: "c-1"}; return &placed }()},
		},
		{
			name:  "ES-20 a stored name that differs from the EventName of the payload",
			store: &rowsStore{rows: []es.StoredEvent{row(1, lineName, placedData)}},
			codec: fixedCodec{value: orderPlaced{Customer: "c-1"}},
		},
		{
			name:  "ES-20 a stored event that RestoreEvent refuses",
			store: &rowsStore{rows: []es.StoredEvent{noID}},
			cause: ddd.ErrIncompleteEvent,
		},
		{
			name:  "ES-20 a store whose Read returns a nil sequence",
			store: &rowsStore{nilSequence: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+" returns ErrBrokenStream, the zero aggregate and the zero Revision", func(t *testing.T) {
			codec := tc.codec
			if codec == nil {
				codec = newCodec(t)
			}
			orders := newOrders(t, tc.store, codec)

			got, revision, err := orders.Load(t.Context(), "o-1")
			if !errors.Is(err, es.ErrBrokenStream) {
				t.Errorf("Load: error %v, want ErrBrokenStream", err)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Errorf("Load: error %v, want it to wrap %v", err, tc.cause)
			}
			if got != nil {
				t.Errorf("Load returned the aggregate %+v with the error, want nil", got)
			}
			if revision != (es.Revision[orderEvent]{}) {
				t.Error("Load returned a non-zero Revision with the error")
			}
		})
	}
}

func TestLoadReturnsTheErrorOfTheStore(t *testing.T) {
	t.Run("Load returns the error the store yields after a good event wrapped with es:, not as ErrBrokenStream, with the zero aggregate and the zero Revision", func(t *testing.T) {
		failure := errors.New("connection lost")
		store := &rowsStore{rows: []es.StoredEvent{row(1, orderPlaced{}.EventName(), `{"Customer":"c-1"}`)}, fail: failure}
		orders := newOrders(t, store, newCodec(t))

		got, revision, err := orders.Load(t.Context(), "o-1")
		if !errors.Is(err, failure) {
			t.Errorf("Load: error %v, want it to wrap %v", err, failure)
		}
		if errors.Is(err, es.ErrBrokenStream) {
			t.Errorf("Load: error %v matches ErrBrokenStream, want only the error of the store", err)
		}
		if err != nil && !strings.HasPrefix(err.Error(), "es: ") {
			t.Errorf("Load: error %q, want the prefix %q", err, "es: ")
		}
		if got != nil {
			t.Errorf("Load returned the aggregate %+v with the error, want nil", got)
		}
		if revision != (es.Revision[orderEvent]{}) {
			t.Error("Load returned a non-zero Revision with the error")
		}
	})
}

func TestLoadRefusesAnEmptyID(t *testing.T) {
	t.Run("ES-26 Load with an empty id returns ErrNoAggregate and calls neither create nor the store", func(t *testing.T) {
		store := &rowsStore{rows: []es.StoredEvent{row(1, orderPlaced{}.EventName(), `{"Customer":"c-1"}`)}}
		var creates atomic.Int64
		create := func(id string) *order {
			creates.Add(1)

			return newOrder(id)
		}
		orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, create, store, newCodec(t))
		if err != nil {
			t.Fatalf("NewAggregateRepository: %v", err)
		}

		got, revision, err := orders.Load(t.Context(), "")
		if !errors.Is(err, es.ErrNoAggregate) {
			t.Errorf("Load with an empty id: error %v, want ErrNoAggregate", err)
		}
		if got != nil {
			t.Errorf("Load returned the aggregate %+v with the error, want nil", got)
		}
		if revision != (es.Revision[orderEvent]{}) {
			t.Error("Load returned a non-zero Revision with the error")
		}
		if diff := cmp.Diff([2]int64{0, 0}, [2]int64{creates.Load(), store.reads.Load()}); diff != "" {
			t.Errorf("calls to create and to Read (-want +got):\n%s", diff)
		}
	})
}

// yielded is one pair a StreamReader yielded, as a test compares it.
type yielded struct {
	ID       string
	Name     string
	Payload  orderEvent
	Metadata ddd.Metadata
	Err      string
}

// drain ranges over seq to its end, never breaking on an error, and
// returns each pair it yielded with the errors it yielded.
func drain(seq iter.Seq2[ddd.Event[orderEvent], error]) ([]yielded, []error) {
	var (
		pairs []yielded
		errs  []error
	)
	for event, err := range seq {
		errs = append(errs, err)
		if err != nil {
			pairs = append(pairs, yielded{Err: "error"})
			continue
		}
		pairs = append(pairs, yielded{ID: event.ID(), Name: event.EventName(), Payload: event.Payload(), Metadata: event.Metadata()})
	}

	return pairs, errs
}

// newReader returns the reader of the streams of orders over store and
// codec.
func newReader(t *testing.T, store es.EventStore, codec es.Codec) *es.StreamReader[orderEvent] {
	t.Helper()

	reader, err := es.NewStreamReader[orderEvent](orderName, store, codec)
	if err != nil {
		t.Fatalf("NewStreamReader: %v", err)
	}

	return reader
}

func TestNewStreamReaderRefusesWhatCannotWork(t *testing.T) {
	codec := newCodec(t)
	store := estest.NewEventStore()

	cases := []struct {
		name          string
		aggregateName string
		store         es.EventStore
		codec         es.Codec
	}{
		{name: "ES-37 an empty name", aggregateName: "", store: store, codec: codec},
		{name: "ES-37 a nil store", aggregateName: orderName, store: nil, codec: codec},
		{name: "ES-37 a typed nil store", aggregateName: orderName, store: (*rowsStore)(nil), codec: codec},
		{name: "ES-37 a nil codec", aggregateName: orderName, store: store, codec: nil},
		{name: "ES-37 a typed nil codec", aggregateName: orderName, store: store, codec: (*marshaling.Registry)(nil)},
	}

	for _, tc := range cases {
		t.Run(tc.name+" returns a nil reader and ErrIncompleteReader", func(t *testing.T) {
			type outcome struct {
				Err       error
				NilReader bool
			}

			reader, err := es.NewStreamReader[orderEvent](tc.aggregateName, tc.store, tc.codec)

			want := outcome{Err: es.ErrIncompleteReader, NilReader: true}
			got := outcome{Err: err, NilReader: reader == nil}
			if diff := cmp.Diff(want, got, cmp.Comparer(sameError)); diff != "" {
				t.Errorf("NewStreamReader: the sentinel itself and a nil reader (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("ES-37 a complete reader is returned with no error", func(t *testing.T) {
		reader, err := es.NewStreamReader[orderEvent](orderName, store, codec)
		if err != nil {
			t.Errorf("NewStreamReader: %v", err)
		}
		if reader == nil {
			t.Error("NewStreamReader returned a nil reader with no error")
		}
	})

	for name, reader := range map[string]*es.StreamReader[orderEvent]{
		"a nil *StreamReader":   nil,
		"the zero StreamReader": {},
	} {
		t.Run("ES-37 Read on "+name+" yields ErrIncompleteReader once", func(t *testing.T) {
			_, errs := drain(reader.Read(t.Context(), "o-1", 1))
			if len(errs) != 1 || !errors.Is(errs[0], es.ErrIncompleteReader) {
				t.Errorf("Read yielded the errors %v, want ErrIncompleteReader once", errs)
			}
		})
	}
}

func TestStreamReaderReadsAStreamFromAVersion(t *testing.T) {
	codec := newCodec(t)
	store := estest.NewEventStore()
	appendStream(t, store, codec, "o-1", orderPlaced{Customer: "c-1"}, lineAdded{SKU: "sku-1"}, orderShipped{})
	appendStream(t, store, codec, "o-2", orderPlaced{Customer: "c-2"})
	reader := newReader(t, store, codec)

	whole := []yielded{
		{ID: "evt-1", Name: "ordering.OrderPlaced", Payload: orderPlaced{Customer: "c-1"}, Metadata: ddd.Metadata{es.StreamVersionKey: 1}},
		{ID: "evt-2", Name: "ordering.LineAdded", Payload: lineAdded{SKU: "sku-1"}, Metadata: ddd.Metadata{es.StreamVersionKey: 2}},
		{ID: "evt-3", Name: "ordering.OrderShipped", Payload: orderShipped{}, Metadata: ddd.Metadata{es.StreamVersionKey: 3}},
	}

	cases := []struct {
		name string
		from int
		want []yielded
	}{
		{name: "ES-35 from 1 yields the whole stream in order", from: 1, want: whole},
		{name: "ES-35 from 2 yields the events at version 2 or later in order", from: 2, want: whole[1:]},
		{name: "ES-35 from the last version yields the last event", from: 3, want: whole[2:]},
		{name: "ES-35 from past the last version yields nothing", from: 4, want: nil},
		{name: "ES-35 from 0 reads from 1", from: 0, want: whole},
		{name: "ES-35 a negative from reads from 1", from: -5, want: whole},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := drain(reader.Read(t.Context(), "o-1", tc.from))
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Read(o-1, %d) (-want +got):\n%s", tc.from, diff)
			}
		})
	}

	t.Run("ES-35 Read reads nothing from the store until the sequence is ranged over", func(t *testing.T) {
		rows := &rowsStore{rows: []es.StoredEvent{row(1, orderPlaced{}.EventName(), `{"Customer":"c-1"}`)}}
		seq := newReader(t, rows, codec).Read(t.Context(), "o-1", 1)
		before := rows.reads.Load()

		drain(seq)

		if diff := cmp.Diff([2]int64{0, 1}, [2]int64{before, rows.reads.Load()}); diff != "" {
			t.Errorf("calls to the Read of the store before and after ranging (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-35 each yielded event belongs to the aggregate of the stream", func(t *testing.T) {
		got := make([][2]string, 0, 1)
		for event, err := range reader.Read(t.Context(), "o-2", 1) {
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			got = append(got, [2]string{event.AggregateName(), event.AggregateID()})
		}
		if diff := cmp.Diff([][2]string{{orderName, "o-2"}}, got); diff != "" {
			t.Errorf("aggregate of each event read from o-2 (-want +got):\n%s", diff)
		}
	})
}

func TestStreamReaderStampsTheStreamVersion(t *testing.T) {
	placedName := orderPlaced{}.EventName()
	lineName := lineAdded{}.EventName()

	wrong := row(1, placedName, `{"Customer":"c-1"}`)
	wrong.Metadata = ddd.Metadata{es.StreamVersionKey: 99, "tenant": "t-1"}
	text := row(2, lineName, `{"SKU":"sku-1"}`)
	text.Metadata = ddd.Metadata{es.StreamVersionKey: "2", "tenant": "t-1"}
	missing := row(3, lineName, `{"SKU":"sku-2"}`)
	missing.Metadata = ddd.Metadata{"tenant": "t-1"}

	store := &rowsStore{rows: []es.StoredEvent{wrong, text, missing}}
	reader := newReader(t, store, newCodec(t))

	t.Run("ES-13 each event holds its stored version under StreamVersionKey, as an int, over a wrong or missing stored value", func(t *testing.T) {
		got := make([]ddd.Metadata, 0, len(store.rows))
		for event, err := range reader.Read(t.Context(), "o-1", 1) {
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			got = append(got, event.Metadata())
		}

		want := []ddd.Metadata{
			{es.StreamVersionKey: 1, "tenant": "t-1"},
			{es.StreamVersionKey: 2, "tenant": "t-1"},
			{es.StreamVersionKey: 3, "tenant": "t-1"},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("metadata of the events read (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-13 the stored metadata is left as it was", func(t *testing.T) {
		drain(reader.Read(t.Context(), "o-1", 1))

		want := ddd.Metadata{es.StreamVersionKey: 99, "tenant": "t-1"}
		if diff := cmp.Diff(want, store.rows[0].Metadata); diff != "" {
			t.Errorf("stored metadata after Read (-want +got):\n%s", diff)
		}
	})
}

func TestStreamReaderStopsAtABrokenEvent(t *testing.T) {
	placedData := `{"Customer":"c-1"}`
	lineData := `{"SKU":"sku-1"}`
	placedName := orderPlaced{}.EventName()
	lineName := lineAdded{}.EventName()

	noID := row(2, lineName, lineData)
	noID.ID = ""
	otherID := row(2, lineName, lineData)
	otherID.Aggregate = ddd.NewEntity("o-2", orderName)
	otherName := row(2, lineName, lineData)
	otherName.Aggregate = ddd.NewEntity("o-1", "billing.Invoice")

	good := yielded{ID: "evt-1", Name: placedName, Payload: orderPlaced{Customer: "c-1"}, Metadata: ddd.Metadata{es.StreamVersionKey: 1}}
	broken := yielded{Err: "error"}

	cases := []struct {
		name  string
		store *rowsStore
		codec es.Codec
		want  []yielded
	}{
		{
			name:  "ES-36 a version gap",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), row(3, lineName, lineData), row(4, lineName, lineData)}},
			want:  []yielded{good, broken},
		},
		{
			name:  "ES-36 a payload that does not decode",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), row(2, lineName, `{"SKU":`), row(3, lineName, lineData)}},
			want:  []yielded{good, broken},
		},
		{
			name:  "ES-36 a decoded payload that is not an E",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), row(2, placedName, placedData)}},
			codec: fixedCodec{value: "ordering.OrderPlaced"},
			want:  []yielded{broken},
		},
		{
			name:  "ES-36 a stored name that differs from the EventName of the payload",
			store: &rowsStore{rows: []es.StoredEvent{row(1, lineName, placedData), row(2, placedName, placedData)}},
			codec: fixedCodec{value: orderPlaced{Customer: "c-1"}},
			want:  []yielded{broken},
		},
		{
			name:  "ES-36 a stored event that RestoreEvent refuses",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), noID, row(3, lineName, lineData)}},
			want:  []yielded{good, broken},
		},
		{
			name:  "ES-36 a stored event of another aggregate ID",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), otherID, row(3, lineName, lineData)}},
			want:  []yielded{good, broken},
		},
		{
			name:  "ES-36 a stored event of another aggregate name",
			store: &rowsStore{rows: []es.StoredEvent{row(1, placedName, placedData), otherName, row(3, lineName, lineData)}},
			want:  []yielded{good, broken},
		},
		{
			name:  "ES-36 a store whose Read returns a nil sequence",
			store: &rowsStore{nilSequence: true},
			want:  []yielded{broken},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+" yields ErrBrokenStream and nothing after it", func(t *testing.T) {
			codec := tc.codec
			if codec == nil {
				codec = newCodec(t)
			}

			got, errs := drain(newReader(t, tc.store, codec).Read(t.Context(), "o-1", 1))
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("what Read yielded (-want +got):\n%s", diff)
			}
			if len(errs) == 0 || !errors.Is(errs[len(errs)-1], es.ErrBrokenStream) {
				t.Errorf("Read yielded the errors %v, want ErrBrokenStream last", errs)
			}
		})
	}
}

func TestStreamReaderRefusesAnEmptyID(t *testing.T) {
	t.Run("ES-46 Read with an empty id yields ErrNoAggregate once and reads nothing from the store", func(t *testing.T) {
		store := &rowsStore{rows: []es.StoredEvent{row(1, orderPlaced{}.EventName(), `{"Customer":"c-1"}`)}}
		reader := newReader(t, store, newCodec(t))

		got, errs := drain(reader.Read(t.Context(), "", 1))
		if diff := cmp.Diff([]yielded{{Err: "error"}}, got); diff != "" {
			t.Errorf("what Read yielded (-want +got):\n%s", diff)
		}
		if len(errs) != 1 || !errors.Is(errs[0], es.ErrNoAggregate) {
			t.Errorf("Read yielded the errors %v, want ErrNoAggregate once", errs)
		}
		if reads := store.reads.Load(); reads != 0 {
			t.Errorf("Read called the Read of the store %d times, want 0", reads)
		}
	})
}
