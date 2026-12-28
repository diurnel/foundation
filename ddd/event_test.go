package ddd_test

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// The names of the events the tests of this package create.
const (
	orderPlacedName    = "ordering.OrderPlaced"
	orderCancelledName = "ordering.OrderCancelled"
	orderShippedName   = "ordering.OrderShipped"
)

// orderEvent is what the order of these tests records: the payload type of
// its aggregate and of the dispatcher its events are published on.
type orderEvent interface {
	EventName() string
}

// orderPlaced is the typed payload of the events these tests create.
type orderPlaced struct {
	Total int
}

// EventName returns the name of the event, through a value receiver.
func (orderPlaced) EventName() string { return orderPlacedName }

// orderCancelled is the payload of the event of a cancelled order.
type orderCancelled struct {
	Reason string
}

// EventName returns the name of the event.
func (orderCancelled) EventName() string { return orderCancelledName }

// orderShipped is the payload of the event of a shipped order.
type orderShipped struct {
	Tracking string
}

// EventName returns the name of the event.
func (orderShipped) EventName() string { return orderShippedName }

// orderDrafted is a payload whose EventName has a pointer receiver, so
// that a nil *orderDrafted can be asked its name without a panic.
type orderDrafted struct {
	Total int
}

// EventName returns the name of the event.
func (*orderDrafted) EventName() string { return "ordering.OrderDrafted" }

// notice is a payload that carries the name of its event in a field, for
// the tests that need events of one payload type under several names. The
// zero notice has no name.
type notice struct {
	Name string
	Text string
}

// EventName returns the name the notice was given.
func (n notice) EventName() string { return n.Name }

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
}

// methods holds what the seven methods of an event return, so that two
// events can be compared method by method. Record holds what ID,
// AggregateID, AggregateName, Metadata and OccurredAt return.
type methods[P any] struct {
	EventName string
	Payload   P
	Record    ddd.EventRecord
}

// methodsOf returns what the seven methods of event return.
func methodsOf[P any](event ddd.Event[P]) methods[P] {
	return methods[P]{
		EventName: event.EventName(),
		Payload:   event.Payload(),
		Record:    recordOf(event),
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
			Record: ddd.EventRecord{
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

	t.Run("DDD-77 restores an event recorded by an aggregate as the original", func(t *testing.T) {
		original := record(t, newOrder(orderID), orderPlaced{Total: 42}, ddd.Metadata{correlationID: "c-1"})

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
}
