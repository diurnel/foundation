package ddd_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

const (
	orderID       = "order-42"
	orderName     = "ordering.Order"
	correlationID = "correlation-id"
)

// order is an aggregate as a product writes one: it embeds
// [ddd.Aggregate] by value, is used through a pointer and changes its state only through its
// table of state changes.
type order struct {
	ddd.Aggregate[orderEvent]

	total    int
	reason   string
	tracking string
	refusal  string
	notices  []string
}

// orderStateChanges is the table through which an order changes its state.
var orderStateChanges = ddd.NewStateChanges[orderEvent](
	ddd.Apply((*order).placed),
	ddd.Apply((*order).cancelled),
	ddd.Apply((*order).shipped),
	ddd.Apply((*order).refused),
	ddd.Apply((*order).noticed),
)

// newOrder returns an order with the given ID and nothing recorded.
func newOrder(id string) *order {
	return &order{Aggregate: ddd.NewAggregate[orderEvent](id, orderName)}
}

// ApplyEvent changes the state of the order from event, through its
// table of state changes.
func (o *order) ApplyEvent(event ddd.Event[orderEvent]) error {
	return orderStateChanges.Apply(o, event)
}

// place records that the order was placed for the given total.
func (o *order) place(total int) (ddd.Event[orderEvent], error) {
	return o.Record(o, orderPlaced{Total: total})
}

// cancel records that the order was cancelled for the given reason.
func (o *order) cancel(reason string) (ddd.Event[orderEvent], error) {
	return o.Record(o, orderCancelled{Reason: reason}, ddd.Metadata{"reason-code": 7})
}

// placed applies an orderPlaced.
func (o *order) placed(event orderPlaced) { o.total = event.Total }

// cancelled applies an orderCancelled.
func (o *order) cancelled(event orderCancelled) { o.reason = event.Reason }

// shipped applies an orderShipped.
func (o *order) shipped(event orderShipped) { o.tracking = event.Tracking }

// refused applies an orderRefused.
func (o *order) refused(event orderRefused) { o.refusal = event.Reason }

// noticed applies a notice.
func (o *order) noticed(event notice) { o.notices = append(o.notices, event.Text) }

// record records payload on o, with o as the EventApplier, and returns the
// recorded event. It stops the test when Record returns an error.
func record(t *testing.T, o *order, payload orderEvent, metadata ...ddd.Metadata) ddd.Event[orderEvent] {
	t.Helper()

	event, err := o.Record(o, payload, metadata...)
	if err != nil {
		t.Fatalf("Record(%#v): %v", payload, err)
	}

	return event
}

// watchedOrder is an order whose ApplyEvent keeps every event it is given
// and the IDs of the uncommitted events at that moment, then returns err
// when it is set and applies the event to the order otherwise.
type watchedOrder struct {
	*order

	applied     []ddd.Event[orderEvent]
	uncommitted [][]string
	err         error
}

// ApplyEvent keeps event and the IDs of the uncommitted events, then
// returns err or applies event to the order.
func (w *watchedOrder) ApplyEvent(event ddd.Event[orderEvent]) error {
	w.applied = append(w.applied, event)
	w.uncommitted = append(w.uncommitted, eventIDs(w.UncommittedEvents()))
	if w.err != nil {
		return w.err
	}

	return w.order.ApplyEvent(event)
}

// payloadEventApplier is an EventApplier of the events of payload type P
// that applies nothing and returns nil.
type payloadEventApplier[P ddd.EventNamer] struct{}

// ApplyEvent returns nil.
func (payloadEventApplier[P]) ApplyEvent(ddd.Event[P]) error { return nil }

// recorded is what a test compares of one uncommitted event.
type recorded struct {
	Name    string
	Payload any
}

// namesAndPayloads returns the name and the payload of each event, in
// order.
func namesAndPayloads(events []ddd.Event[orderEvent]) []recorded {
	got := make([]recorded, 0, len(events))
	for _, event := range events {
		got = append(got, recorded{Name: event.EventName(), Payload: event.Payload()})
	}

	return got
}

// eventIDs returns the ID of each event, in order.
func eventIDs(events []ddd.Event[orderEvent]) []string {
	ids := make([]string, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID())
	}

	return ids
}

// exportedMethods returns the sorted names of the exported methods of typ.
func exportedMethods(typ reflect.Type) []string {
	names := make([]string, 0, typ.NumMethod())
	for method := range typ.Methods() {
		names = append(names, method.Name)
	}
	slices.Sort(names)

	return names
}

// exportedFields returns the names of the exported fields of the struct
// typ, embedded ones included.
func exportedFields(typ reflect.Type) []string {
	var names []string
	for field := range typ.Fields() {
		if field.IsExported() {
			names = append(names, field.Name)
		}
	}

	return names
}

// checkUUIDv7 reports every way in which id is not a UUID version 7 in its
// 36-character lowercase text form.
func checkUUIDv7(t *testing.T, id string) {
	t.Helper()

	if len(id) != 36 {
		t.Fatalf("ID %q has %d characters, want 36", id, len(id))
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				t.Errorf("ID %q has %q at position %d, want a hyphen", id, c, i)
			}
		default:
			if !strings.ContainsRune("0123456789abcdef", c) {
				t.Errorf("ID %q has %q at position %d, want a lowercase hexadecimal digit", id, c, i)
			}
		}
	}
	if id[14] != '7' {
		t.Errorf("ID %q has version %q, want 7", id, id[14])
	}
	if !strings.ContainsRune("89ab", rune(id[19])) {
		t.Errorf("ID %q has variant digit %q, want one of 8, 9, a, b (bits 10)", id, id[19])
	}
}

func TestAggregate(t *testing.T) {
	t.Run("an aggregate created with an ID and a name returns them and has no uncommitted event", func(t *testing.T) {
		aggregate := ddd.NewAggregate[orderEvent](orderID, orderName)

		if diff := cmp.Diff(orderID, aggregate.ID()); diff != "" {
			t.Errorf("ID (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderName, aggregate.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}
		if got := aggregate.UncommittedEvents(); len(got) != 0 {
			t.Errorf("UncommittedEvents returned %d events, want none", len(got))
		}
	})

	t.Run("DDD-02 two aggregates with the same ID are equal", func(t *testing.T) {
		aggregate := ddd.NewAggregate[orderEvent](orderID, orderName)
		other := ddd.NewAggregate[orderEvent](orderID, "billing.Invoice")

		if !aggregate.Equals(&other) {
			t.Error("Equals = false, want true")
		}
	})

	t.Run("DDD-03 two aggregates with different IDs are not equal", func(t *testing.T) {
		aggregate := ddd.NewAggregate[orderEvent](orderID, orderName)
		other := ddd.NewAggregate[orderEvent]("order-43", orderName)

		if aggregate.Equals(&other) {
			t.Error("Equals = true, want false")
		}
		if aggregate.Equals(nil) {
			t.Error("Equals(nil) = true, want false")
		}
		var none *ddd.Aggregate[orderEvent]
		if aggregate.Equals(none) {
			t.Error("Equals(nil *Aggregate) = true, want false")
		}
	})
}

func TestAggregateRecord(t *testing.T) {
	t.Run("DDD-04 returns the recorded event, named by its payload, and keeps each one in the order of recording", func(t *testing.T) {
		aggregate := newOrder(orderID)
		payloads := []orderEvent{
			orderPlaced{Total: 10},
			orderCancelled{Reason: "late"},
			orderShipped{},
			orderPlaced{Total: 10},
		}

		returned := make([]ddd.Event[orderEvent], 0, len(payloads))
		for i, payload := range payloads {
			event, err := aggregate.Record(aggregate, payload)
			if err != nil {
				t.Fatalf("Record %d: %v", i, err)
			}
			if event == nil {
				t.Fatalf("Record %d returned a nil event and a nil error", i)
			}
			if diff := cmp.Diff(payload.EventName(), event.EventName()); diff != "" {
				t.Errorf("Record %d: EventName of the returned event (-want +got):\n%s", i, diff)
			}
			if diff := cmp.Diff(any(payload), any(event.Payload())); diff != "" {
				t.Errorf("Record %d: Payload of the returned event (-want +got):\n%s", i, diff)
			}
			returned = append(returned, event)
		}

		want := []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 10}},
			{Name: orderCancelledName, Payload: orderCancelled{Reason: "late"}},
			{Name: orderShippedName, Payload: orderShipped{}},
			{Name: orderPlacedName, Payload: orderPlaced{Total: 10}},
		}
		if diff := cmp.Diff(want, namesAndPayloads(returned)); diff != "" {
			t.Errorf("returned events (-want +got):\n%s", diff)
		}

		uncommitted := aggregate.UncommittedEvents()
		if diff := cmp.Diff(want, namesAndPayloads(uncommitted)); diff != "" {
			t.Errorf("uncommitted events (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(eventIDs(returned), eventIDs(uncommitted)); diff != "" {
			t.Errorf("IDs of the uncommitted events against the ones Record returned (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-04 records through a struct that embeds the aggregate by value", func(t *testing.T) {
		o := newOrder(orderID)

		if _, err := o.place(10); err != nil {
			t.Fatalf("place: %v", err)
		}
		if _, err := o.cancel("late"); err != nil {
			t.Fatalf("cancel: %v", err)
		}

		if diff := cmp.Diff(orderID, o.ID()); diff != "" {
			t.Errorf("ID (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderName, o.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}
		if !o.Equals(newOrder(orderID)) {
			t.Error("Equals with an order of the same ID = false, want true")
		}
		if o.Equals(newOrder("order-43")) {
			t.Error("Equals with an order of another ID = true, want false")
		}

		events := o.UncommittedEvents()
		want := []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 10}},
			{Name: orderCancelledName, Payload: orderCancelled{Reason: "late"}},
		}
		if diff := cmp.Diff(want, namesAndPayloads(events)); diff != "" {
			t.Fatalf("uncommitted events (-want +got):\n%s", diff)
		}
		for i, event := range events {
			if diff := cmp.Diff(orderName, event.AggregateName()); diff != "" {
				t.Errorf("event %d: AggregateName (-want +got):\n%s", i, diff)
			}
			if diff := cmp.Diff(orderID, event.AggregateID()); diff != "" {
				t.Errorf("event %d: AggregateID (-want +got):\n%s", i, diff)
			}
		}
		if diff := cmp.Diff(ddd.Metadata{"reason-code": 7}, events[1].Metadata()); diff != "" {
			t.Errorf("metadata of the second event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(10, o.total); diff != "" {
			t.Errorf("total (-want +got):\n%s", diff)
		}

		o.CommitEvents()
		if got := o.UncommittedEvents(); len(got) != 0 {
			t.Errorf("UncommittedEvents after CommitEvents returned %d events, want none", len(got))
		}
	})

	t.Run("DDD-05 gives the event the aggregate's name and ID and the instant of the call", func(t *testing.T) {
		aggregate := newOrder(orderID)

		before := time.Now()
		returned := record(t, aggregate, orderPlaced{Total: 42})
		after := time.Now()

		events := aggregate.UncommittedEvents()
		if len(events) != 1 {
			t.Fatalf("UncommittedEvents returned %d events, want 1", len(events))
		}

		for _, c := range []struct {
			name  string
			event ddd.Event[orderEvent]
		}{
			{name: "returned", event: returned},
			{name: "uncommitted", event: events[0]},
		} {
			if diff := cmp.Diff(orderName, c.event.AggregateName()); diff != "" {
				t.Errorf("%s: AggregateName (-want +got):\n%s", c.name, diff)
			}
			if diff := cmp.Diff(orderID, c.event.AggregateID()); diff != "" {
				t.Errorf("%s: AggregateID (-want +got):\n%s", c.name, diff)
			}
			occurredAt := c.event.OccurredAt()
			if occurredAt.Before(before) || occurredAt.After(after) {
				t.Errorf("%s: OccurredAt %v is not between %v and %v", c.name, occurredAt, before, after)
			}
		}
	})

	t.Run("DDD-14 gives a recorded event a UUID version 7 in lowercase text whose timestamp is the instant of the call", func(t *testing.T) {
		aggregate := newOrder(orderID)

		before := time.Now()
		record(t, aggregate, orderPlaced{Total: 42})
		record(t, aggregate, orderCancelled{Reason: "late"})
		after := time.Now()

		events := aggregate.UncommittedEvents()
		if len(events) != 2 {
			t.Fatalf("UncommittedEvents returned %d events, want 2", len(events))
		}
		for i, event := range events {
			id := event.ID()
			checkUUIDv7(t, id)

			timestamp := idTimestamp(t, id)
			if timestamp.Before(before.Truncate(time.Millisecond)) || timestamp.After(after) {
				t.Errorf("event %d: ID timestamp %v is not between %v and %v", i, timestamp, before.Truncate(time.Millisecond), after)
			}
		}
		if events[0].ID() == events[1].ID() {
			t.Errorf("both events have the ID %q, want two different IDs", events[0].ID())
		}
	})

	t.Run("DDD-06 holds the caller's entries and no other, a later value winning", func(t *testing.T) {
		aggregate := newOrder(orderID)

		returned := record(
			t,
			aggregate,
			orderPlaced{Total: 42},
			ddd.Metadata{correlationID: "c-1", "tenant": "acme", "aggregate-id": "given-id"},
			ddd.Metadata{"tenant": "globex", "attempt": 2},
		)

		want := ddd.Metadata{
			correlationID:  "c-1",
			"tenant":       "globex",
			"attempt":      2,
			"aggregate-id": "given-id",
		}
		if diff := cmp.Diff(want, returned.Metadata()); diff != "" {
			t.Errorf("Metadata of the returned event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, aggregate.UncommittedEvents()[0].Metadata()); diff != "" {
			t.Errorf("Metadata of the uncommitted event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-06 holds no entry when the caller gave no metadata", func(t *testing.T) {
		aggregate := newOrder(orderID)

		returned := record(t, aggregate, orderPlaced{Total: 42})

		got := returned.Metadata()
		if got == nil {
			t.Fatal("Metadata() = nil, want an empty map")
		}
		if diff := cmp.Diff(ddd.Metadata{}, got); diff != "" {
			t.Errorf("Metadata of the returned event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(ddd.Metadata{}, aggregate.UncommittedEvents()[0].Metadata()); diff != "" {
			t.Errorf("Metadata of the uncommitted event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-09 leaves a metadata slice with spare capacity and every map in it unchanged", func(t *testing.T) {
		aggregate := newOrder(orderID)
		metadata := []ddd.Metadata{
			{correlationID: "c-1"},
			{"sentinel": true},
		}

		record(t, aggregate, orderPlaced{Total: 42}, metadata[:1]...)

		wantSlice := []ddd.Metadata{
			{correlationID: "c-1"},
			{"sentinel": true},
		}
		if diff := cmp.Diff(wantSlice, metadata[:2]); diff != "" {
			t.Errorf("the caller's slice after Record (-want +got):\n%s", diff)
		}

		wantEvent := ddd.Metadata{correlationID: "c-1"}
		if diff := cmp.Diff(wantEvent, aggregate.UncommittedEvents()[0].Metadata()); diff != "" {
			t.Errorf("Metadata of the event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-09 keeps the event's metadata when the caller changes a map after Record", func(t *testing.T) {
		aggregate := newOrder(orderID)
		given := ddd.Metadata{correlationID: "c-1"}

		record(t, aggregate, orderPlaced{Total: 42}, given)
		given.Set(correlationID, "c-2")
		given.Set("added", true)

		want := ddd.Metadata{correlationID: "c-1"}
		if diff := cmp.Diff(want, aggregate.UncommittedEvents()[0].Metadata()); diff != "" {
			t.Errorf("Metadata of the event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-10 returns the aggregate's name and ID when no metadata was given", func(t *testing.T) {
		aggregate := newOrder(orderID)

		returned := record(t, aggregate, orderPlaced{Total: 42})

		for _, c := range []struct {
			name  string
			event ddd.Event[orderEvent]
		}{
			{name: "returned", event: returned},
			{name: "uncommitted", event: aggregate.UncommittedEvents()[0]},
		} {
			if diff := cmp.Diff(orderName, c.event.AggregateName()); diff != "" {
				t.Errorf("%s: AggregateName (-want +got):\n%s", c.name, diff)
			}
			if diff := cmp.Diff(orderID, c.event.AggregateID()); diff != "" {
				t.Errorf("%s: AggregateID (-want +got):\n%s", c.name, diff)
			}
		}
	})

	t.Run("DDD-10 returns the aggregate's name and ID without reading them from the metadata", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(
			t,
			aggregate,
			orderPlaced{Total: 42},
			ddd.Metadata{"aggregate-name": "given.Name", "aggregate-id": "given-id", correlationID: "c-1"},
		)
		event := aggregate.UncommittedEvents()[0]

		metadata := event.Metadata()
		for _, key := range metadata.Keys() {
			metadata.Del(key)
		}
		if diff := cmp.Diff(ddd.Metadata{}, metadata); diff != "" {
			t.Fatalf("metadata after every entry was deleted (-want +got):\n%s", diff)
		}

		if diff := cmp.Diff(orderName, event.AggregateName()); diff != "" {
			t.Errorf("AggregateName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderID, event.AggregateID()); diff != "" {
			t.Errorf("AggregateID (-want +got):\n%s", diff)
		}

		again := aggregate.UncommittedEvents()[0]
		if diff := cmp.Diff(orderName, again.AggregateName()); diff != "" {
			t.Errorf("AggregateName on the next call (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderID, again.AggregateID()); diff != "" {
			t.Errorf("AggregateID on the next call (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-11 applies and records on the zero Aggregate with an empty aggregate name and ID", func(t *testing.T) {
		var aggregate order

		returned, err := aggregate.Record(&aggregate, orderPlaced{Total: 42})
		if err != nil {
			t.Fatalf("Record on the zero Aggregate: error = %v, want nil", err)
		}
		if returned == nil {
			t.Fatal("Record on the zero Aggregate returned a nil event")
		}
		if diff := cmp.Diff(42, aggregate.total); diff != "" {
			t.Errorf("total applied (-want +got):\n%s", diff)
		}

		if diff := cmp.Diff("", aggregate.ID()); diff != "" {
			t.Errorf("ID (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("", aggregate.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}

		events := aggregate.UncommittedEvents()
		want := []recorded{{Name: orderPlacedName, Payload: orderPlaced{Total: 42}}}
		if diff := cmp.Diff(want, namesAndPayloads(events)); diff != "" {
			t.Fatalf("uncommitted events (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, namesAndPayloads([]ddd.Event[orderEvent]{returned})); diff != "" {
			t.Errorf("returned event (-want +got):\n%s", diff)
		}
		for _, c := range []struct {
			name  string
			event ddd.Event[orderEvent]
		}{
			{name: "returned", event: returned},
			{name: "uncommitted", event: events[0]},
		} {
			if diff := cmp.Diff("", c.event.AggregateName()); diff != "" {
				t.Errorf("%s: AggregateName (-want +got):\n%s", c.name, diff)
			}
			if diff := cmp.Diff("", c.event.AggregateID()); diff != "" {
				t.Errorf("%s: AggregateID (-want +got):\n%s", c.name, diff)
			}
		}
	})

	t.Run("DDD-58 refuses a nil payload and a nil pointer held as the payload, and records nothing", func(t *testing.T) {
		var (
			nilInterface  orderEvent
			valueReceiver *orderPlaced
			pointerRecv   *orderDrafted
		)

		for _, c := range []struct {
			name    string
			payload orderEvent
		}{
			{name: "nil interface", payload: nilInterface},
			{name: "nil pointer, value receiver", payload: valueReceiver},
			{name: "nil pointer, pointer receiver", payload: pointerRecv},
		} {
			aggregate := newOrder(orderID)
			record(t, aggregate, orderPlaced{Total: 42})

			event, err := aggregate.Record(aggregate, c.payload, ddd.Metadata{correlationID: "c-1"})
			if !errors.Is(err, ddd.ErrNilPayload) {
				t.Errorf("%s: Record error = %v, want one matching %v", c.name, err, ddd.ErrNilPayload)
			}
			if event != nil {
				t.Errorf("%s: Record returned the event %v, want nil", c.name, event)
			}

			want := []recorded{{Name: orderPlacedName, Payload: orderPlaced{Total: 42}}}
			if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
				t.Errorf("%s: uncommitted events after the refused Record (-want +got):\n%s", c.name, diff)
			}
		}
	})

	t.Run("DDD-58 refuses a nil pointer on an aggregate whose event type is that pointer type", func(t *testing.T) {
		var aggregate ddd.Aggregate[*orderPlaced]

		event, err := aggregate.Record(payloadEventApplier[*orderPlaced]{}, nil)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("Record error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("Record returned the event %v, want nil", event)
		}
		if got := aggregate.UncommittedEvents(); len(got) != 0 {
			t.Errorf("UncommittedEvents returned %d events, want none", len(got))
		}
	})

	t.Run("DDD-59 refuses a payload whose event name is empty, and records nothing", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(t, aggregate, orderPlaced{Total: 42})

		event, err := aggregate.Record(aggregate, notice{Text: "no name"}, ddd.Metadata{correlationID: "c-1"})
		if !errors.Is(err, ddd.ErrUnnamedEvent) {
			t.Errorf("Record error = %v, want one matching %v", err, ddd.ErrUnnamedEvent)
		}
		if event != nil {
			t.Errorf("Record returned the event %v, want nil", event)
		}

		want := []recorded{{Name: orderPlacedName, Payload: orderPlaced{Total: 42}}}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after the refused Record (-want +got):\n%s", diff)
		}

		record(t, aggregate, notice{Name: orderShippedName})
		want = []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 42}},
			{Name: orderShippedName, Payload: notice{Name: orderShippedName}},
		}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after a named payload (-want +got):\n%s", diff)
		}
	})
}

func TestAggregateRecordApplies(t *testing.T) {
	t.Run("DDD-61 calls ApplyEvent once with the event it returns, before keeping it, and the state it changed is visible", func(t *testing.T) {
		watched := &watchedOrder{order: newOrder(orderID)}
		earlier := record(t, watched.order, orderShipped{Tracking: "tracking-1"})

		returned, err := watched.Record(watched, orderPlaced{Total: 10})
		if err != nil {
			t.Fatalf("Record: %v", err)
		}

		if len(watched.applied) != 1 {
			t.Fatalf("ApplyEvent called %d times, want 1", len(watched.applied))
		}
		if diff := cmp.Diff(seenOf(returned), seenOf(watched.applied[0])); diff != "" {
			t.Errorf("the event ApplyEvent was given against the one Record returned (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([][]string{{earlier.ID()}}, watched.uncommitted); diff != "" {
			t.Errorf("IDs of the uncommitted events inside ApplyEvent (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(10, watched.total); diff != "" {
			t.Errorf("total once Record returned (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{earlier.ID(), returned.ID()}, eventIDs(watched.UncommittedEvents())); diff != "" {
			t.Errorf("IDs of the uncommitted events once Record returned (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-62 returns an error matching the one ApplyEvent returned, and records nothing", func(t *testing.T) {
		errRefused := errors.New("refused by the aggregate")
		watched := &watchedOrder{order: newOrder(orderID), err: errRefused}
		record(t, watched.order, orderShipped{Tracking: "tracking-1"})

		event, err := watched.Record(watched, orderPlaced{Total: 10}, ddd.Metadata{correlationID: "c-1"})
		if !errors.Is(err, errRefused) {
			t.Errorf("Record error = %v, want one matching %v", err, errRefused)
		}
		if event != nil {
			t.Errorf("Record returned the event %v, want nil", event)
		}
		if len(watched.applied) != 1 {
			t.Errorf("ApplyEvent called %d times, want 1", len(watched.applied))
		}

		want := []recorded{{Name: orderShippedName, Payload: orderShipped{Tracking: "tracking-1"}}}
		if diff := cmp.Diff(want, namesAndPayloads(watched.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after the refused Record (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(0, watched.total); diff != "" {
			t.Errorf("total after the refused Record (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-62 returns the error of the table of state changes for a payload it has no entry for, and records nothing", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(t, aggregate, orderShipped{Tracking: "tracking-1"})

		event, err := aggregate.Record(aggregate, &orderDrafted{Total: 10})
		if !errors.Is(err, ddd.ErrUnappliedEvent) {
			t.Errorf("Record error = %v, want one matching %v", err, ddd.ErrUnappliedEvent)
		}
		if event != nil {
			t.Errorf("Record returned the event %v, want nil", event)
		}

		want := []recorded{{Name: orderShippedName, Payload: orderShipped{Tracking: "tracking-1"}}}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after the refused Record (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-73 refuses a nil EventApplier and a nil pointer held as the EventApplier, and records nothing", func(t *testing.T) {
		var none *order

		for _, c := range []struct {
			name string
			to   ddd.EventApplier[orderEvent]
		}{
			{name: "nil interface", to: nil},
			{name: "nil pointer of type", to: none},
		} {
			aggregate := newOrder(orderID)
			record(t, aggregate, orderShipped{Tracking: "tracking-1"})

			event, err := aggregate.Record(c.to, orderPlaced{Total: 10})
			if !errors.Is(err, ddd.ErrNilApplier) {
				t.Errorf("%s: Record error = %v, want one matching %v", c.name, err, ddd.ErrNilApplier)
			}
			if event != nil {
				t.Errorf("%s: Record returned the event %v, want nil", c.name, event)
			}

			want := []recorded{{Name: orderShippedName, Payload: orderShipped{Tracking: "tracking-1"}}}
			if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
				t.Errorf("%s: uncommitted events after the refused Record (-want +got):\n%s", c.name, diff)
			}
		}
	})
}

func TestAggregateUncommittedEvents(t *testing.T) {
	t.Run("DDD-07 returns no event after CommitEvents", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(t, aggregate, orderPlaced{Total: 42})
		record(t, aggregate, orderCancelled{Reason: "late"})
		if got := aggregate.UncommittedEvents(); len(got) != 2 {
			t.Fatalf("UncommittedEvents before CommitEvents returned %d events, want 2", len(got))
		}

		aggregate.CommitEvents()

		if got := aggregate.UncommittedEvents(); len(got) != 0 {
			t.Errorf("UncommittedEvents after CommitEvents returned %d events, want none", len(got))
		}
	})

	t.Run("DDD-07 returns only the events recorded after CommitEvents", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(t, aggregate, orderPlaced{Total: 42})
		taken := aggregate.UncommittedEvents()

		aggregate.CommitEvents()
		aggregate.CommitEvents()
		record(t, aggregate, orderShipped{Tracking: "tracking-1"})

		want := []recorded{{Name: orderShippedName, Payload: orderShipped{Tracking: "tracking-1"}}}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after a commit and a record (-want +got):\n%s", diff)
		}
		wantTaken := []recorded{{Name: orderPlacedName, Payload: orderPlaced{Total: 42}}}
		if diff := cmp.Diff(wantTaken, namesAndPayloads(taken)); diff != "" {
			t.Errorf("the slice taken before the commit (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-08 returns its recorded events unchanged after the returned slice was changed", func(t *testing.T) {
		aggregate := newOrder(orderID)
		record(t, aggregate, orderPlaced{Total: 42})
		record(t, aggregate, orderCancelled{Reason: "late"})
		record(t, aggregate, orderShipped{Tracking: "tracking-1"})
		aggregate.CommitEvents()
		record(t, aggregate, orderPlaced{Total: 42})
		record(t, aggregate, orderCancelled{Reason: "late"})

		returned := aggregate.UncommittedEvents()
		returned[0] = returned[1]
		returned[1] = nil
		returned = append(returned, returned[0], returned[0])
		clear(returned[:1])

		want := []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 42}},
			{Name: orderCancelledName, Payload: orderCancelled{Reason: "late"}},
		}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after the returned slice changed (-want +got):\n%s", diff)
		}

		record(t, aggregate, orderShipped{Tracking: "tracking-1"})
		want = []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 42}},
			{Name: orderCancelledName, Payload: orderCancelled{Reason: "late"}},
			{Name: orderShippedName, Payload: orderShipped{Tracking: "tracking-1"}},
		}
		if diff := cmp.Diff(want, namesAndPayloads(aggregate.UncommittedEvents())); diff != "" {
			t.Errorf("uncommitted events after one more Record (-want +got):\n%s", diff)
		}
	})
}

func TestExportedAPI(t *testing.T) {
	t.Run("DDD-12 Entity offers only ID, Name and Equals, and no exported field", func(t *testing.T) {
		entity := reflect.TypeFor[ddd.Entity]()

		if diff := cmp.Diff([]string{"Equals", "ID", "Name"}, exportedMethods(entity)); diff != "" {
			t.Errorf("exported methods of Entity (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"Equals", "ID", "Name"}, exportedMethods(reflect.PointerTo(entity))); diff != "" {
			t.Errorf("exported methods of *Entity (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string(nil), exportedFields(entity)); diff != "" {
			t.Errorf("exported fields of Entity (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-12 Aggregate offers Record as its only way to add an event, no setter and no exported field", func(t *testing.T) {
		aggregate := reflect.TypeFor[*ddd.Aggregate[orderEvent]]()

		want := []string{"CommitEvents", "Equals", "ID", "Name", "Record", "UncommittedEvents"}
		if diff := cmp.Diff(want, exportedMethods(aggregate)); diff != "" {
			t.Errorf("exported methods of *Aggregate (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string(nil), exportedFields(aggregate.Elem())); diff != "" {
			t.Errorf("exported fields of Aggregate (-want +got):\n%s", diff)
		}
	})
}
