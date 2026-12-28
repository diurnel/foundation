package dddtest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/ddd/dddtest"
)

// note is the payload of the events these tests create. It carries the
// name of its event, so that one payload type serves several event names.
type note struct {
	Name string
	Text string
}

// EventName returns the name the note was given.
func (n note) EventName() string { return n.Name }

// newEvent returns an event with the given name whose payload holds text.
// It stops the test when the event cannot be created.
func newEvent(t *testing.T, name, text string) ddd.Event[note] {
	t.Helper()

	event, err := ddd.NewEvent(note{Name: name, Text: text})
	if err != nil {
		t.Fatalf("NewEvent(%s, %s): %v", name, text, err)
	}

	return event
}

// seen is what a test compares of one recorded event.
type seen struct {
	ID      string
	Name    string
	Payload string
}

// seenOf returns the ID, the name and the payload of each event, in order.
func seenOf(events []ddd.Event[note]) []seen {
	got := make([]seen, 0, len(events))
	for _, event := range events {
		got = append(got, seen{ID: event.ID(), Name: event.EventName(), Payload: event.Payload().Text})
	}

	return got
}

// idsOf returns the sorted IDs of the events.
func idsOf(events []ddd.Event[note]) []string {
	ids := make([]string, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID())
	}
	slices.Sort(ids)

	return ids
}

func TestHandler(t *testing.T) {
	t.Run("DDD-44 the zero handler records nothing and reports no event", func(t *testing.T) {
		var handler dddtest.Handler[note]

		if got := handler.Events(); len(got) != 0 {
			t.Errorf("Events() of the zero handler holds %d events, want 0", len(got))
		}
	})

	t.Run("DDD-44 events are reported in the order received and nil is returned by default", func(t *testing.T) {
		var handler dddtest.Handler[note]
		events := []ddd.Event[note]{
			newEvent(t, "ordering.OrderPlaced", "first"),
			newEvent(t, "ordering.OrderCancelled", "second"),
			newEvent(t, "ordering.OrderPlaced", "third"),
		}

		for _, event := range events {
			if err := handler.HandleEvent(context.Background(), event); err != nil {
				t.Errorf("HandleEvent(%s) = %v, want nil", event.Payload(), err)
			}
		}

		if diff := cmp.Diff(seenOf(events), seenOf(handler.Events())); diff != "" {
			t.Errorf("events recorded (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-44 the configured error is returned and the event is still recorded", func(t *testing.T) {
		errConfigured := errors.New("projection is down")
		handler := dddtest.Handler[note]{Err: errConfigured}
		events := []ddd.Event[note]{
			newEvent(t, "ordering.OrderPlaced", "first"),
			newEvent(t, "ordering.OrderCancelled", "second"),
		}

		for _, event := range events {
			err := handler.HandleEvent(context.Background(), event)
			if !errors.Is(err, errConfigured) {
				t.Errorf("HandleEvent(%s) = %v, want the configured error", event.Payload(), err)
			}
		}

		if diff := cmp.Diff(seenOf(events), seenOf(handler.Events())); diff != "" {
			t.Errorf("events recorded while failing (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-44 changing the slice Events returned does not change the handler", func(t *testing.T) {
		var handler dddtest.Handler[note]
		events := []ddd.Event[note]{
			newEvent(t, "ordering.OrderPlaced", "first"),
			newEvent(t, "ordering.OrderCancelled", "second"),
		}
		for _, event := range events {
			if err := handler.HandleEvent(context.Background(), event); err != nil {
				t.Fatalf("HandleEvent(%s): %v", event.Payload(), err)
			}
		}

		returned := handler.Events()
		returned[0] = returned[1]
		returned[1] = nil
		returned = append(returned, returned[0])
		clear(returned[:1])

		if diff := cmp.Diff(seenOf(events), seenOf(handler.Events())); diff != "" {
			t.Errorf("events recorded after the returned slice changed (-want +got):\n%s", diff)
		}

		third := newEvent(t, "ordering.OrderShipped", "third")
		if err := handler.HandleEvent(context.Background(), third); err != nil {
			t.Fatalf("HandleEvent(third): %v", err)
		}
		if diff := cmp.Diff(seenOf(append(events, third)), seenOf(handler.Events())); diff != "" {
			t.Errorf("events recorded after one more HandleEvent (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-44 a dispatcher delivers to the handler and returns its error", func(t *testing.T) {
		errConfigured := errors.New("projection is down")
		dispatcher := ddd.NewEventDispatcher[note]()
		all := &dddtest.Handler[note]{}
		placedOnly := &dddtest.Handler[note]{}
		failing := &dddtest.Handler[note]{Err: errConfigured}

		if err := dispatcher.Subscribe(all); err != nil {
			t.Fatalf("Subscribe(all): %v", err)
		}
		if err := dispatcher.Subscribe(placedOnly, "ordering.OrderPlaced"); err != nil {
			t.Fatalf("Subscribe(placedOnly): %v", err)
		}
		if err := dispatcher.Subscribe(failing, "ordering.OrderShipped"); err != nil {
			t.Fatalf("Subscribe(failing): %v", err)
		}

		placed := newEvent(t, "ordering.OrderPlaced", "first")
		cancelled := newEvent(t, "ordering.OrderCancelled", "second")
		shipped := newEvent(t, "ordering.OrderShipped", "third")

		if err := dispatcher.Publish(context.Background(), placed, cancelled); err != nil {
			t.Fatalf("Publish(placed, cancelled) = %v, want nil", err)
		}
		if err := dispatcher.Publish(context.Background(), shipped); !errors.Is(err, errConfigured) {
			t.Errorf("Publish(shipped) = %v, want the configured error", err)
		}

		wantAll := seenOf([]ddd.Event[note]{placed, cancelled, shipped})
		if diff := cmp.Diff(wantAll, seenOf(all.Events())); diff != "" {
			t.Errorf("events of the handler of every event (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(seenOf([]ddd.Event[note]{placed}), seenOf(placedOnly.Events())); diff != "" {
			t.Errorf("events of the handler of OrderPlaced (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(seenOf([]ddd.Event[note]{shipped}), seenOf(failing.Events())); diff != "" {
			t.Errorf("events of the failing handler (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-44 concurrent HandleEvent records every event", func(t *testing.T) {
		const (
			workers         = 8
			eventsPerWorker = 200
		)

		errConfigured := errors.New("projection is down")
		handler := dddtest.Handler[note]{Err: errConfigured}

		batches := make([][]ddd.Event[note], workers)
		every := make([]ddd.Event[note], 0, workers*eventsPerWorker)
		for w := range batches {
			batches[w] = newEvents(t, w, eventsPerWorker)
			every = append(every, batches[w]...)
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, batch := range batches {
			wg.Go(func() {
				<-start
				handleAll(t, &handler, batch, errConfigured)
			})
		}
		wg.Go(func() {
			<-start
			for range eventsPerWorker {
				_ = handler.Events()
			}
		})

		close(start)
		wg.Wait()

		if diff := cmp.Diff(idsOf(every), idsOf(handler.Events())); diff != "" {
			t.Errorf("IDs of the events recorded concurrently (-want +got):\n%s", diff)
		}
	})
}

// newEvents returns count events whose payloads name the worker and their
// position.
func newEvents(t *testing.T, worker, count int) []ddd.Event[note] {
	t.Helper()

	events := make([]ddd.Event[note], 0, count)
	for n := range count {
		events = append(events, newEvent(t, "ordering.OrderPlaced", fmt.Sprintf("%d-%d", worker, n)))
	}

	return events
}

// handleAll gives every event to handler and reports a call that does not
// return want.
func handleAll(t *testing.T, handler *dddtest.Handler[note], events []ddd.Event[note], want error) {
	t.Helper()

	for _, event := range events {
		if err := handler.HandleEvent(context.Background(), event); !errors.Is(err, want) {
			t.Errorf("HandleEvent(%s) = %v, want %v", event.Payload(), err, want)
		}
	}
}
