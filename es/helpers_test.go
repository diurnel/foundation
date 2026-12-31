package es_test

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
	"github.com/diurnel/foundation/marshaling"
)

// orderName is the name of the aggregate in the streams of the tests.
const orderName = "ordering.Order"

// newCodec returns a codec that encodes the facts of an order as JSON. Its
// Unmarshal returns a pointer to the decoded fact, as marshaling does.
func newCodec(t *testing.T) *marshaling.Registry {
	t.Helper()

	codec := marshaling.New()
	json := marshaling.NewJSON()

	_, placedErr := marshaling.Register[orderPlaced](codec, orderPlaced{}.EventName(), json)
	_, lineErr := marshaling.Register[lineAdded](codec, lineAdded{}.EventName(), json)
	_, shippedErr := marshaling.Register[orderShipped](codec, orderShipped{}.EventName(), json)

	for _, err := range []error{placedErr, lineErr, shippedErr} {
		if err != nil {
			t.Fatalf("registering the facts of an order: %v", err)
		}
	}

	return codec
}

// newOrders returns the repository of orders over store and codec.
func newOrders(t *testing.T, store es.EventStore, codec es.Codec) *es.Repository[*order, orderEvent] {
	t.Helper()

	orders, err := es.NewAggregateRepository[*order, orderEvent](orderName, newOrder, store, codec)
	if err != nil {
		t.Fatalf("NewAggregateRepository: %v", err)
	}

	return orders
}

// appendStream appends facts to the stream of the order id, as stored
// events numbered from 1, without going through the repository.
func appendStream(t *testing.T, store es.EventStore, codec es.Codec, id string, facts ...orderEvent) {
	t.Helper()

	appendStreamOf(t, store, codec, ddd.NewEntity(id, orderName), facts...)
}

// appendStreamOf appends facts to stream, as stored events numbered from
// 1, without going through a repository.
func appendStreamOf(t *testing.T, store es.EventStore, codec es.Codec, stream ddd.Entity, facts ...orderEvent) {
	t.Helper()

	occurredAt := time.Date(2026, time.March, 4, 10, 0, 0, 0, time.UTC)

	for index, fact := range facts {
		data, err := codec.Marshal(fact.EventName(), fact)
		if err != nil {
			t.Fatalf("encoding %s: %v", fact.EventName(), err)
		}

		stored := es.StoredEvent{
			EventRecord: ddd.EventRecord{
				ID:         fmt.Sprintf("evt-%d", index+1),
				Aggregate:  stream,
				OccurredAt: occurredAt.Add(time.Duration(index) * time.Minute),
			},
			Name:    fact.EventName(),
			Data:    data,
			Version: index + 1,
		}

		if err := store.Append(t.Context(), stream, index, stored); err != nil {
			t.Fatalf("appending version %d: %v", index+1, err)
		}
	}
}

// orderState is what the tests compare of an order.
type orderState struct {
	ID       string
	Customer string
	Status   string
	Lines    []string
	Applied  []string
}

func stateOf(o *order) orderState {
	return orderState{ID: o.id, Customer: o.customer, Status: o.status, Lines: o.lines, Applied: o.applied}
}

// appendCall is one call to the Append of a recordingStore.
type appendCall struct {
	Stream   ddd.Entity
	Expected int
	Event    es.StoredEvent
}

// recordingStore is an es.EventStore in memory that records each call to
// Append.
type recordingStore struct {
	store   es.EventStore
	mu      sync.Mutex
	appends []appendCall
}

func newRecordingStore() *recordingStore {
	return &recordingStore{store: estest.NewEventStore()}
}

func (s *recordingStore) Append(ctx context.Context, stream ddd.Entity, expected int, event es.StoredEvent) error {
	s.mu.Lock()
	s.appends = append(s.appends, appendCall{Stream: stream, Expected: expected, Event: event})
	s.mu.Unlock()

	return s.store.Append(ctx, stream, expected, event)
}

func (s *recordingStore) Read(ctx context.Context, stream ddd.Entity, from int) iter.Seq2[es.StoredEvent, error] {
	return s.store.Read(ctx, stream, from)
}

func (s *recordingStore) calls() []appendCall {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]appendCall(nil), s.appends...)
}

// storedEvents returns every event that store holds in stream.
func storedEvents(t *testing.T, store es.EventStore, stream ddd.Entity) []es.StoredEvent {
	t.Helper()

	return slices.Collect(func(yield func(es.StoredEvent) bool) {
		for event, err := range store.Read(t.Context(), stream, 1) {
			if err != nil {
				t.Fatalf("reading %v: %v", stream, err)
			}
			if !yield(event) {
				return
			}
		}
	})
}

// countingCodec is an es.Codec that counts each call to Marshal.
type countingCodec struct {
	codec    es.Codec
	marshals atomic.Int64
}

func (c *countingCodec) Marshal(name string, v any) ([]byte, error) {
	c.marshals.Add(1)

	return c.codec.Marshal(name, v)
}

func (c *countingCodec) Unmarshal(name string, data []byte) (any, error) {
	return c.codec.Unmarshal(name, data)
}

func (c *countingCodec) count() int {
	return int(c.marshals.Load())
}
