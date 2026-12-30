package ddd_test

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
)

// mustEvent returns the event NewEvent creates for payload, and stops the
// test when NewEvent returns an error.
func mustEvent[P ddd.EventNamer](t *testing.T, payload P, metadata ...ddd.Metadata) ddd.Event[P] {
	t.Helper()

	event, err := ddd.NewEvent(payload, metadata...)
	if err != nil {
		t.Fatalf("NewEvent(%#v): %v", payload, err)
	}

	return event
}

// idTimestamp returns the instant held in the first 48 bits of a UUID in
// its text form, as Unix time in milliseconds.
func idTimestamp(t *testing.T, id string) time.Time {
	t.Helper()

	raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil {
		t.Fatalf("ID %q is not hexadecimal: %v", id, err)
	}
	if len(raw) != 16 {
		t.Fatalf("ID %q holds %d bytes, want 16", id, len(raw))
	}

	var millis int64
	for _, b := range raw[:6] {
		millis = millis<<8 | int64(b)
	}

	return time.UnixMilli(millis)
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

func TestNewEvent(t *testing.T) {
	t.Run("DDD-13 returns an event named by the payload, with the typed payload and no aggregate", func(t *testing.T) {
		payload := orderPlaced{Total: 10}

		event, err := ddd.NewEvent(payload)
		if err != nil {
			t.Fatalf("NewEvent: %v", err)
		}
		hasType[ddd.Event[orderPlaced]](&event)

		if diff := cmp.Diff(payload.EventName(), event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderPlacedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(payload, event.Payload()); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
		total := event.Payload().Total
		hasType[int](&total)
		if total != 10 {
			t.Errorf("Payload().Total = %d, want %d", total, 10)
		}
		if diff := cmp.Diff("", event.AggregateName()); diff != "" {
			t.Errorf("AggregateName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("", event.AggregateID()); diff != "" {
			t.Errorf("AggregateID (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-13 names the event as a payload that carries its name says", func(t *testing.T) {
		payload := notice{Name: orderShippedName, Text: "tracking-1"}

		event := mustEvent(t, payload, ddd.Metadata{"aggregate-name": "forged.Name", "aggregate-id": "forged-id"})

		if diff := cmp.Diff(orderShippedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(payload, event.Payload()); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("", event.AggregateName()); diff != "" {
			t.Errorf("AggregateName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("", event.AggregateID()); diff != "" {
			t.Errorf("AggregateID (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-14 gives the event a UUID version 7 in lowercase text whose timestamp is the instant of the call", func(t *testing.T) {
		before := time.Now()
		event := mustEvent(t, orderPlaced{Total: 42})
		after := time.Now()

		id := event.ID()
		checkUUIDv7(t, id)

		timestamp := idTimestamp(t, id)
		if timestamp.Before(before.Truncate(time.Millisecond)) || timestamp.After(after) {
			t.Errorf("ID timestamp %v is not between %v and %v", timestamp, before.Truncate(time.Millisecond), after)
		}

		occurredAt := event.OccurredAt()
		if occurredAt.Before(before) || occurredAt.After(after) {
			t.Errorf("OccurredAt %v is not between %v and %v", occurredAt, before, after)
		}
	})

	t.Run("DDD-15 gives 1000 events 1000 different IDs", func(t *testing.T) {
		const events = 1000

		ids := make(map[string]struct{}, events)
		for range events {
			ids[mustEvent(t, orderPlaced{Total: 42}).ID()] = struct{}{}
		}

		if len(ids) != events {
			t.Errorf("%d events have %d distinct IDs, want %d", events, len(ids), events)
		}
	})

	t.Run("DDD-16 holds every entry of several metadata values, a later value winning", func(t *testing.T) {
		event := mustEvent(
			t,
			orderPlaced{Total: 42},
			ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"},
			ddd.Metadata{"tenant": "globex", "attempt": 2},
			ddd.Metadata{"attempt": 3, "causation-id": "k-9"},
		)

		want := ddd.Metadata{
			"correlation-id": "c-1",
			"tenant":         "globex",
			"attempt":        3,
			"causation-id":   "k-9",
		}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-16 gives an event created with no metadata an empty map that is not nil", func(t *testing.T) {
		event := mustEvent(t, orderPlaced{Total: 42})

		got := event.Metadata()
		if got == nil {
			t.Fatal("Metadata() = nil, want an empty map")
		}
		if diff := cmp.Diff(ddd.Metadata{}, got); diff != "" {
			t.Errorf("Metadata (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-17 returns its metadata unchanged after the returned map was changed", func(t *testing.T) {
		event := mustEvent(
			t,
			orderPlaced{Total: 42},
			ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"},
		)

		returned := event.Metadata()
		returned.Set("tenant", "globex")
		returned.Set("added", true)
		returned.Del("correlation-id")

		want := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata after the returned map changed (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-17 returns its metadata unchanged after a value given to NewEvent was changed", func(t *testing.T) {
		given := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}
		event := mustEvent(t, orderPlaced{Total: 42}, given)

		given.Set("tenant", "globex")
		given.Set("added", true)
		given.Del("correlation-id")

		want := ddd.Metadata{"correlation-id": "c-1", "tenant": "acme"}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata after the given value changed (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-58 refuses a nil payload and a nil pointer held as the payload", func(t *testing.T) {
		var (
			nilInterface orderEvent
			nilValueRecv *orderPlaced
			nilPointer   *orderDrafted
		)

		event, err := ddd.NewEvent(nilInterface)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewEvent(nil interface) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewEvent(nil interface) returned the event %v, want nil", event)
		}

		held, err := ddd.NewEvent[orderEvent](nilValueRecv)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewEvent(nil pointer held in an interface) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if held != nil {
			t.Errorf("NewEvent(nil pointer held in an interface) returned the event %v, want nil", held)
		}

		valueReceiver, err := ddd.NewEvent(nilValueRecv)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewEvent(nil pointer, value receiver) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if valueReceiver != nil {
			t.Errorf("NewEvent(nil pointer, value receiver) returned the event %v, want nil", valueReceiver)
		}

		pointerReceiver, err := ddd.NewEvent(nilPointer)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewEvent(nil pointer, pointer receiver) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if pointerReceiver != nil {
			t.Errorf("NewEvent(nil pointer, pointer receiver) returned the event %v, want nil", pointerReceiver)
		}
	})

	t.Run("DDD-58 accepts a pointer that is not nil as the payload", func(t *testing.T) {
		payload := &orderDrafted{Total: 42}

		event, err := ddd.NewEvent(payload)
		if err != nil {
			t.Fatalf("NewEvent: %v", err)
		}
		if event.Payload() != payload {
			t.Errorf("Payload() = %p, want the pointer given, %p", event.Payload(), payload)
		}
		if diff := cmp.Diff("ordering.OrderDrafted", event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-59 refuses a payload whose event name is empty", func(t *testing.T) {
		event, err := ddd.NewEvent(notice{Text: "no name"}, ddd.Metadata{"correlation-id": "c-1"})
		if !errors.Is(err, ddd.ErrUnnamedEvent) {
			t.Errorf("NewEvent error = %v, want one matching %v", err, ddd.ErrUnnamedEvent)
		}
		if errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewEvent error = %v, want none matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewEvent returned the event %v, want nil", event)
		}
	})

	checkPlainData(t, func(payload ddd.EventNamer) (ddd.Event[ddd.EventNamer], error) {
		return ddd.NewEvent(payload)
	})
}

// mustAggregateEvent returns the event NewAggregateEvent creates for
// aggregate and payload, and stops the test when NewAggregateEvent returns
// an error.
func mustAggregateEvent[P ddd.EventNamer](t *testing.T, aggregate ddd.Entity, payload P, metadata ...ddd.Metadata) ddd.Event[P] {
	t.Helper()

	event, err := ddd.NewAggregateEvent(aggregate, payload, metadata...)
	if err != nil {
		t.Fatalf("NewAggregateEvent(%v, %#v): %v", aggregate, payload, err)
	}

	return event
}

func TestNewAggregateEvent(t *testing.T) {
	order := ddd.NewEntity(orderID, orderName)

	t.Run("DDD-82 returns an event named by the payload, with the payload and the entity's name and ID", func(t *testing.T) {
		payload := orderPlaced{Total: 42}

		before := time.Now()
		event, err := ddd.NewAggregateEvent(order, payload)
		after := time.Now()
		if err != nil {
			t.Fatalf("NewAggregateEvent: %v", err)
		}
		hasType[ddd.Event[orderPlaced]](&event)

		if diff := cmp.Diff(orderPlacedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(payload, event.Payload()); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderName, event.AggregateName()); diff != "" {
			t.Errorf("AggregateName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderID, event.AggregateID()); diff != "" {
			t.Errorf("AggregateID (-want +got):\n%s", diff)
		}
		occurredAt := event.OccurredAt()
		if occurredAt.Before(before) || occurredAt.After(after) {
			t.Errorf("OccurredAt %v is not between %v and %v", occurredAt, before, after)
		}
	})

	t.Run("DDD-82 names the event as a payload that carries its name says, whatever the metadata holds", func(t *testing.T) {
		payload := notice{Name: orderShippedName, Text: "tracking-1"}

		event := mustAggregateEvent(t, order, payload, ddd.Metadata{"aggregate-name": "forged.Name", "aggregate-id": "forged-id"})

		if diff := cmp.Diff(orderShippedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderName, event.AggregateName()); diff != "" {
			t.Errorf("AggregateName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderID, event.AggregateID()); diff != "" {
			t.Errorf("AggregateID (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-14 gives the event a UUID version 7 in lowercase text whose timestamp is the instant of the call", func(t *testing.T) {
		before := time.Now()
		event := mustAggregateEvent(t, order, orderPlaced{Total: 42})
		after := time.Now()

		id := event.ID()
		checkUUIDv7(t, id)

		timestamp := idTimestamp(t, id)
		if timestamp.Before(before.Truncate(time.Millisecond)) || timestamp.After(after) {
			t.Errorf("ID timestamp %v is not between %v and %v", timestamp, before.Truncate(time.Millisecond), after)
		}
	})

	t.Run("DDD-14 gives two events of one aggregate two different UUIDs version 7 whose timestamps are the instants of the calls", func(t *testing.T) {
		before := time.Now()
		events := []ddd.Event[orderEvent]{
			mustAggregateEvent[orderEvent](t, order, orderPlaced{Total: 42}),
			mustAggregateEvent[orderEvent](t, order, orderCancelled{Reason: "late"}),
		}
		after := time.Now()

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

	t.Run("DDD-83 holds the caller's entries and no other, a later value winning", func(t *testing.T) {
		event := mustAggregateEvent(
			t,
			order,
			orderPlaced{Total: 42},
			ddd.Metadata{correlationID: "c-1", "tenant": "acme"},
			ddd.Metadata{"tenant": "globex", "attempt": 2},
			ddd.Metadata{"attempt": 3, "causation-id": "k-9"},
		)

		want := ddd.Metadata{
			correlationID:  "c-1",
			"tenant":       "globex",
			"attempt":      3,
			"causation-id": "k-9",
		}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-83 gives an event created with no metadata an empty map that is not nil", func(t *testing.T) {
		event := mustAggregateEvent(t, order, orderPlaced{Total: 42})

		got := event.Metadata()
		if got == nil {
			t.Fatal("Metadata() = nil, want an empty map")
		}
		if diff := cmp.Diff(ddd.Metadata{}, got); diff != "" {
			t.Errorf("Metadata (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-83 leaves a metadata slice with spare capacity and every map in it unchanged", func(t *testing.T) {
		metadata := []ddd.Metadata{
			{correlationID: "c-1", "tenant": "acme"},
			{"tenant": "globex"},
			{"sentinel": true},
		}

		event := mustAggregateEvent(t, order, orderPlaced{Total: 42}, metadata[:2]...)

		wantSlice := []ddd.Metadata{
			{correlationID: "c-1", "tenant": "acme"},
			{"tenant": "globex"},
			{"sentinel": true},
		}
		if diff := cmp.Diff(wantSlice, metadata[:3]); diff != "" {
			t.Errorf("the caller's slice after NewAggregateEvent (-want +got):\n%s", diff)
		}

		wantEvent := ddd.Metadata{correlationID: "c-1", "tenant": "globex"}
		if diff := cmp.Diff(wantEvent, event.Metadata()); diff != "" {
			t.Errorf("Metadata of the event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-83 keeps the event's metadata when the caller changes a map after the call", func(t *testing.T) {
		given := ddd.Metadata{correlationID: "c-1"}
		event := mustAggregateEvent(t, order, orderPlaced{Total: 42}, given)

		given.Set(correlationID, "c-2")
		given.Set("added", true)

		want := ddd.Metadata{correlationID: "c-1"}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata after the given value changed (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-84 refuses an entity with an empty ID or an empty name", func(t *testing.T) {
		tests := []struct {
			name      string
			aggregate ddd.Entity
		}{
			{"refuses an empty ID", ddd.NewEntity("", orderName)},
			{"refuses an empty name", ddd.NewEntity(orderID, "")},
			{"refuses the zero Entity", ddd.Entity{}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				event, err := ddd.NewAggregateEvent(tt.aggregate, orderPlaced{Total: 42})
				if !errors.Is(err, ddd.ErrIncompleteEvent) {
					t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrIncompleteEvent)
				}
				if event != nil {
					t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
				}
			})
		}
	})

	t.Run("DDD-58 refuses a nil payload and a nil pointer held as the payload", func(t *testing.T) {
		var (
			nilInterface orderEvent
			nilValueRecv *orderPlaced
			nilPointer   *orderDrafted
		)

		event, err := ddd.NewAggregateEvent(order, nilInterface)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent(nil interface) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent(nil interface) returned the event %v, want nil", event)
		}

		held, err := ddd.NewAggregateEvent[orderEvent](order, nilValueRecv)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent(nil pointer held in an interface) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if held != nil {
			t.Errorf("NewAggregateEvent(nil pointer held in an interface) returned the event %v, want nil", held)
		}

		valueReceiver, err := ddd.NewAggregateEvent(order, nilValueRecv)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent(nil pointer, value receiver) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if valueReceiver != nil {
			t.Errorf("NewAggregateEvent(nil pointer, value receiver) returned the event %v, want nil", valueReceiver)
		}

		pointerReceiver, err := ddd.NewAggregateEvent(order, nilPointer)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent(nil pointer, pointer receiver) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if pointerReceiver != nil {
			t.Errorf("NewAggregateEvent(nil pointer, pointer receiver) returned the event %v, want nil", pointerReceiver)
		}
	})

	t.Run("DDD-58 refuses a nil pointer whose methods have a pointer receiver, held as the event type of the aggregate", func(t *testing.T) {
		var nilPointer *orderDrafted

		event, err := ddd.NewAggregateEvent[orderEvent](order, nilPointer, ddd.Metadata{correlationID: "c-1"})
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
		}
	})

	t.Run("DDD-58 refuses a nil pointer when the event type is that pointer type", func(t *testing.T) {
		event, err := ddd.NewAggregateEvent[*orderPlaced](order, nil)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
		}
	})

	t.Run("DDD-58 refuses a nil payload before an incomplete entity", func(t *testing.T) {
		var nilPointer *orderDrafted

		event, err := ddd.NewAggregateEvent(ddd.Entity{}, nilPointer)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if errors.Is(err, ddd.ErrIncompleteEvent) {
			t.Errorf("NewAggregateEvent error = %v, want none matching %v", err, ddd.ErrIncompleteEvent)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
		}
	})

	t.Run("DDD-59 refuses a payload whose event name is empty", func(t *testing.T) {
		event, err := ddd.NewAggregateEvent(order, notice{Text: "no name"}, ddd.Metadata{correlationID: "c-1"})
		if !errors.Is(err, ddd.ErrUnnamedEvent) {
			t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrUnnamedEvent)
		}
		if errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("NewAggregateEvent error = %v, want none matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
		}
	})

	t.Run("DDD-59 accepts a payload of the same type once it carries a name", func(t *testing.T) {
		event, err := ddd.NewAggregateEvent[orderEvent](order, notice{Name: orderShippedName})
		if err != nil {
			t.Fatalf("NewAggregateEvent: %v", err)
		}
		if diff := cmp.Diff(orderShippedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderEvent(notice{Name: orderShippedName}), event.Payload()); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-59 refuses an unnamed payload before an incomplete entity", func(t *testing.T) {
		event, err := ddd.NewAggregateEvent(ddd.Entity{}, notice{Text: "no name"})
		if !errors.Is(err, ddd.ErrUnnamedEvent) {
			t.Errorf("NewAggregateEvent error = %v, want one matching %v", err, ddd.ErrUnnamedEvent)
		}
		if errors.Is(err, ddd.ErrIncompleteEvent) {
			t.Errorf("NewAggregateEvent error = %v, want none matching %v", err, ddd.ErrIncompleteEvent)
		}
		if event != nil {
			t.Errorf("NewAggregateEvent returned the event %v, want nil", event)
		}
	})

	checkPlainData(t, func(payload ddd.EventNamer) (ddd.Event[ddd.EventNamer], error) {
		return ddd.NewAggregateEvent(order, payload)
	})
}

// methods holds what the seven methods of an event return, so that two
// events can be compared method by method. Stored holds what ID,
// AggregateID, AggregateName, Metadata and OccurredAt return.
type methods[P any] struct {
	EventName string
	Payload   P
	Stored    ddd.EventRecord
}

// methodsOf returns what the seven methods of event return.
func methodsOf[P any](event ddd.Event[P]) methods[P] {
	return methods[P]{
		EventName: event.EventName(),
		Payload:   event.Payload(),
		Stored:    recordOf(event),
	}
}

// compareEntities lets cmp compare two entities, whose fields are
// unexported, by the ID and name they return.
var compareEntities = cmp.Comparer(func(a, b ddd.Entity) bool {
	return a.ID() == b.ID() && a.Name() == b.Name()
})

// recordOf returns what a store keeps of event besides its payload.
func recordOf[P any](event ddd.Event[P]) ddd.EventRecord {
	return ddd.EventRecord{
		ID:         event.ID(),
		Aggregate:  ddd.NewEntity(event.AggregateID(), event.AggregateName()),
		Metadata:   event.Metadata(),
		OccurredAt: event.OccurredAt(),
	}
}

// mustRestore returns the event RestoreEvent rebuilds, and stops the test
// when RestoreEvent returns an error.
func mustRestore[P ddd.EventNamer](t *testing.T, payload P, stored ddd.EventRecord) ddd.Event[P] {
	t.Helper()

	event, err := ddd.RestoreEvent(payload, stored)
	if err != nil {
		t.Fatalf("RestoreEvent(%#v, %#v): %v", payload, stored, err)
	}

	return event
}

func TestRestoreEvent(t *testing.T) {
	occurredAt := time.Date(2026, time.March, 4, 10, 30, 0, 0, time.UTC)

	t.Run("DDD-76 restores the ID, instant, aggregate and metadata of the record", func(t *testing.T) {
		payload := orderPlaced{Total: 42}
		record := ddd.EventRecord{
			ID:         "evt-from-another-store",
			Aggregate:  ddd.NewEntity(orderID, orderName),
			Metadata:   ddd.Metadata{correlationID: "c-1"},
			OccurredAt: occurredAt,
		}

		event := mustRestore(t, payload, record)

		want := methods[orderPlaced]{
			EventName: orderPlacedName,
			Payload:   payload,
			Stored: ddd.EventRecord{
				ID:         "evt-from-another-store",
				Aggregate:  ddd.NewEntity(orderID, orderName),
				Metadata:   ddd.Metadata{correlationID: "c-1"},
				OccurredAt: occurredAt,
			},
		}
		if diff := cmp.Diff(want, methodsOf(event), compareEntities); diff != "" {
			t.Errorf("restored event (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-77 restores the event of a fact a domain method returned as the original", func(t *testing.T) {
		fact, err := newOrder(orderID).place(42)
		if err != nil {
			t.Fatalf("place: %v", err)
		}
		original := recorded(t, fact, ddd.Metadata{correlationID: "c-1"})

		restored := mustRestore(t, original.Payload(), recordOf(original))

		if diff := cmp.Diff(methodsOf(original), methodsOf(restored), compareEntities); diff != "" {
			t.Errorf("restored event against the original (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-77 restores an event created by NewAggregateEvent as the original", func(t *testing.T) {
		original := mustAggregateEvent(t, ddd.NewEntity(orderID, orderName), orderPlaced{Total: 42}, ddd.Metadata{correlationID: "c-1"})

		restored := mustRestore(t, original.Payload(), recordOf(original))

		if diff := cmp.Diff(methodsOf(original), methodsOf(restored), compareEntities); diff != "" {
			t.Errorf("restored event against the original (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-77 restores an event no aggregate recorded as the original", func(t *testing.T) {
		original := mustEvent(t, notice{Name: orderShippedName, Text: "tracking-1"})

		restored := mustRestore(t, original.Payload(), recordOf(original))

		if diff := cmp.Diff(methodsOf(original), methodsOf(restored), compareEntities); diff != "" {
			t.Errorf("restored event against the original (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-78 refuses a record with an empty ID or a zero instant", func(t *testing.T) {
		tests := []struct {
			name   string
			record ddd.EventRecord
		}{
			{"refuses an empty ID", ddd.EventRecord{OccurredAt: occurredAt}},
			{"refuses a zero OccurredAt", ddd.EventRecord{ID: "evt-1"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				event, err := ddd.RestoreEvent(orderPlaced{Total: 42}, tt.record)
				if !errors.Is(err, ddd.ErrIncompleteEvent) {
					t.Errorf("RestoreEvent error = %v, want one matching %v", err, ddd.ErrIncompleteEvent)
				}
				if event != nil {
					t.Errorf("RestoreEvent returned the event %v, want nil", event)
				}
			})
		}
	})

	t.Run("DDD-79 refuses a nil payload, a nil pointer held as the payload and an unnamed payload", func(t *testing.T) {
		var (
			nilInterface orderEvent
			nilPointer   *orderDrafted
		)
		complete := ddd.EventRecord{ID: "evt-1", OccurredAt: occurredAt}

		event, err := ddd.RestoreEvent(nilInterface, complete)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("RestoreEvent(nil interface) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if event != nil {
			t.Errorf("RestoreEvent(nil interface) returned the event %v, want nil", event)
		}

		pointer, err := ddd.RestoreEvent(nilPointer, complete)
		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("RestoreEvent(nil pointer) error = %v, want one matching %v", err, ddd.ErrNilPayload)
		}
		if pointer != nil {
			t.Errorf("RestoreEvent(nil pointer) returned the event %v, want nil", pointer)
		}

		unnamed, err := ddd.RestoreEvent(notice{Text: "no name"}, complete)
		if !errors.Is(err, ddd.ErrUnnamedEvent) {
			t.Errorf("RestoreEvent(unnamed payload) error = %v, want one matching %v", err, ddd.ErrUnnamedEvent)
		}
		if unnamed != nil {
			t.Errorf("RestoreEvent(unnamed payload) returned the event %v, want nil", unnamed)
		}
	})

	t.Run("DDD-80 keeps its metadata after the record's and the returned map were changed", func(t *testing.T) {
		given := ddd.Metadata{correlationID: "c-1", "tenant": "acme"}
		event := mustRestore(t, orderPlaced{Total: 42}, ddd.EventRecord{ID: "evt-1", Metadata: given, OccurredAt: occurredAt})

		given.Set("tenant", "globex")
		given.Del(correlationID)

		returned := event.Metadata()
		returned.Set("added", true)
		returned.Del("tenant")

		want := ddd.Metadata{correlationID: "c-1", "tenant": "acme"}
		if diff := cmp.Diff(want, event.Metadata()); diff != "" {
			t.Errorf("Metadata after the maps changed (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-80 gives an event restored with no metadata an empty map that is not nil", func(t *testing.T) {
		event := mustRestore(t, orderPlaced{Total: 42}, ddd.EventRecord{ID: "evt-1", OccurredAt: occurredAt})

		got := event.Metadata()
		if got == nil {
			t.Fatal("Metadata() = nil, want an empty map")
		}
		if diff := cmp.Diff(ddd.Metadata{}, got); diff != "" {
			t.Errorf("Metadata (-want +got):\n%s", diff)
		}
	})

	checkPlainData(t, func(payload ddd.EventNamer) (ddd.Event[ddd.EventNamer], error) {
		return ddd.RestoreEvent(payload, ddd.EventRecord{ID: "evt-1", OccurredAt: occurredAt})
	})
}

// embedsNamer is a payload that is not plain data: its EventName is
// promoted from the interface it embeds, so a zero embedsNamer, whose
// interface is nil, panics when asked its name.
type embedsNamer struct {
	ddd.EventNamer
	Total int
}

// embedsPointer is a payload that is not plain data: its EventName is
// promoted through the pointer it embeds, so a zero embedsPointer, whose
// pointer is nil, panics when asked its name.
type embedsPointer struct {
	*orderPlaced
}

// embedsDeepNamer embeds by value a struct that embeds an interface, so
// the interface is two levels deep.
type embedsDeepNamer struct {
	embedsNamer
}

// embedsPlain embeds by value a payload that is plain data, and is plain
// data itself: its EventName is the one orderPlaced gives.
type embedsPlain struct {
	orderPlaced
	Note string
}

// nilNamer is a function type whose own EventName calls it, so that a nil
// nilNamer panics when asked its name.
type nilNamer func() string

// EventName returns what the function returns.
func (f nilNamer) EventName() string { return f() }

// embedsFunc is a payload that is not plain data: its EventName is the one
// of the function type it embeds, which panics when the function is nil.
type embedsFunc struct {
	nilNamer
}

// labels, tags and feed are a map, a slice and a channel type, for the
// payloads that embed a kind that can be nil.
type (
	labels map[string]string
	tags   []string
	feed   chan string
)

// embedsMap, embedsSlice and embedsChan are payloads that are not plain
// data: each embeds a kind that can be nil.
type (
	embedsMap struct {
		orderPlaced
		labels
	}
	embedsSlice struct {
		orderPlaced
		tags
	}
	embedsChan struct {
		orderPlaced
		feed
	}
)

// namedNilFields is plain data: its slice and its map are named fields,
// which promote nothing.
type namedNilFields struct {
	orderPlaced
	Items  []string
	Labels map[string]string
}

// checkPlainData runs the DDD-90 subtests against create, a function that
// creates or restores an event from a payload: a payload that is not plain
// data is refused with ErrOpaquePayload, without its EventName being
// called, after a nil payload and before an empty name; a payload that
// embeds a plain struct by value is accepted.
func checkPlainData(t *testing.T, create func(ddd.EventNamer) (ddd.Event[ddd.EventNamer], error)) {
	t.Helper()

	var nilOpaque *embedsNamer

	refused := []struct {
		name    string
		payload ddd.EventNamer
		want    error
	}{
		{
			name:    "DDD-90 refuses a struct that embeds a nil interface providing EventName",
			payload: embedsNamer{Total: 42},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a struct that embeds a nil pointer to a struct whose EventName is promoted",
			payload: embedsPointer{},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a pointer to a struct that embeds a nil pointer",
			payload: &embedsPointer{},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses an interface embedded two levels deep, inside a struct embedded by value",
			payload: embedsDeepNamer{},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a struct that embeds a nil function type whose own EventName calls it",
			payload: embedsFunc{},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a struct that embeds a map type, even one that is not nil",
			payload: embedsMap{orderPlaced: orderPlaced{Total: 42}, labels: labels{"tenant": "acme"}},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a struct that embeds a slice type, even one that is not nil",
			payload: embedsSlice{orderPlaced: orderPlaced{Total: 42}, tags: tags{"gift"}},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a struct that embeds a channel type, even one that is not nil",
			payload: embedsChan{orderPlaced: orderPlaced{Total: 42}, feed: make(feed)},
			want:    ddd.ErrOpaquePayload,
		},
		{
			name:    "DDD-90 refuses a nil pointer of a type that is not plain data as a nil payload",
			payload: nilOpaque,
			want:    ddd.ErrNilPayload,
		},
		{
			name:    "DDD-90 refuses a payload that is not plain data before its empty name",
			payload: embedsNamer{EventNamer: notice{}},
			want:    ddd.ErrOpaquePayload,
		},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			event, err := create(tc.payload)
			if diff := cmp.Diff(tc.want, err, cmpopts.EquateErrors()); diff != "" {
				t.Errorf("error (-want +got):\n%s", diff)
			}
			if event != nil {
				t.Errorf("returned the event %v, want nil", event)
			}
		})
	}

	t.Run("DDD-90 accepts a payload that embeds a plain struct by value", func(t *testing.T) {
		payload := embedsPlain{orderPlaced: orderPlaced{Total: 42}, Note: "gift"}

		event, err := create(payload)
		if diff := cmp.Diff(nil, err, cmpopts.EquateErrors()); diff != "" {
			t.Fatalf("error (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderPlacedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(ddd.EventNamer(payload), event.Payload(), cmp.AllowUnexported(embedsPlain{})); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-90 accepts a payload whose nil slice and nil map are named fields", func(t *testing.T) {
		payload := namedNilFields{orderPlaced: orderPlaced{Total: 42}}

		event, err := create(payload)
		if diff := cmp.Diff(nil, err, cmpopts.EquateErrors()); diff != "" {
			t.Fatalf("error (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(orderPlacedName, event.EventName()); diff != "" {
			t.Errorf("EventName (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(ddd.EventNamer(payload), event.Payload(), cmp.AllowUnexported(namedNilFields{})); diff != "" {
			t.Errorf("Payload (-want +got):\n%s", diff)
		}
	})
}
