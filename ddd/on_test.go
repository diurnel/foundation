package ddd_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/diurnel/foundation/ddd"
)

// seen is what a test compares of an event a handler was given.
type seen struct {
	ID            string
	Name          string
	Payload       any
	Metadata      ddd.Metadata
	OccurredAt    time.Time
	AggregateName string
	AggregateID   string
}

// seenOf returns what a test compares of event.
func seenOf[P any](event ddd.Event[P]) seen {
	return seen{
		ID:            event.ID(),
		Name:          event.EventName(),
		Payload:       event.Payload(),
		Metadata:      event.Metadata(),
		OccurredAt:    event.OccurredAt(),
		AggregateName: event.AggregateName(),
		AggregateID:   event.AggregateID(),
	}
}

// reasoned is implemented by the payloads that carry a reason.
type reasoned interface {
	reason() string
}

// reasonedOrderEvent is a fact of the order that carries a reason.
type reasonedOrderEvent interface {
	orderEvent
	reasoned
}

// reason returns the reason the order was cancelled for.
func (c orderCancelled) reason() string { return c.Reason }

// reason returns the reason the order was refused for.
func (r orderRefused) reason() string { return r.Reason }

// placedThenCancelled returns the events of an order that was placed and
// then cancelled, each wrapping the fact its domain method returned.
func placedThenCancelled(t *testing.T) []ddd.Event[orderEvent] {
	t.Helper()

	o := newOrder(orderID)
	placed, err := o.place(250)
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	cancelled, err := o.cancel("out of stock")
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}

	return []ddd.Event[orderEvent]{recorded(t, placed), recorded(t, cancelled)}
}

// cancelledContext returns a context that is already cancelled. A publish
// on it returns an error as soon as one handler is subscribed to the
// event, and nil when none is, which is how a test proves that nothing
// was subscribed.
func cancelledContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
}

func TestOn(t *testing.T) {
	t.Run("DDD-51 calls the handler once with the payload typed and the rest of the published event", func(t *testing.T) {
		published := recorded(t, orderPlaced{Total: 250}, ddd.Metadata{correlationID: "c-1"})

		var got []seen
		var payloads []orderPlaced
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderPlaced]) error {
			got = append(got, seenOf(event))
			payloads = append(payloads, event.Payload())

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		if err := dispatcher.Publish(t.Context(), published); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := []seen{{
			ID:            published.ID(),
			Name:          orderPlacedName,
			Payload:       orderPlaced{Total: 250},
			Metadata:      ddd.Metadata{correlationID: "c-1"},
			OccurredAt:    published.OccurredAt(),
			AggregateName: orderName,
			AggregateID:   orderID,
		}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("events differ (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]orderPlaced{{Total: 250}}, payloads); diff != "" {
			t.Errorf("typed payloads differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-51 gives the handler the context of the publish", func(t *testing.T) {
		type key struct{}
		ctx := context.WithValue(t.Context(), key{}, "trace-9")

		var got []any
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(ctx context.Context, _ ddd.Event[orderPlaced]) error {
			got = append(got, ctx.Value(key{}))

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		if err := dispatcher.Publish(ctx, placedThenCancelled(t)...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		if diff := cmp.Diff([]any{"trace-9"}, got); diff != "" {
			t.Errorf("context values differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-51 calls a handler of an interface for every payload that implements it", func(t *testing.T) {
		events := append(placedThenCancelled(t), recorded(t, orderRefused{Reason: "no credit"}))

		var got []string
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[reasonedOrderEvent]) error {
			got = append(got, event.EventName()+":"+event.Payload().reason())

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		if err := dispatcher.Publish(t.Context(), events...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := []string{
			orderCancelledName + ":out of stock",
			"ordering.OrderRefused:no credit",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-51 calls a handler of the dispatcher's own event type for every event", func(t *testing.T) {
		events := placedThenCancelled(t)

		var got []string
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderEvent]) error {
			got = append(got, event.Payload().EventName())

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		if err := dispatcher.Publish(t.Context(), events...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		if diff := cmp.Diff([]string{orderPlacedName, orderCancelledName}, got); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-52 does not call the handler for a payload of another type", func(t *testing.T) {
		events := append(placedThenCancelled(t), recorded(t, orderShipped{Tracking: "T-1"}))

		var placed []orderPlaced
		var cancelled []orderCancelled
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderPlaced]) error {
			placed = append(placed, event.Payload())

			return nil
		})
		if err != nil {
			t.Fatalf("On(orderPlaced): %v", err)
		}
		err = ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderCancelled]) error {
			cancelled = append(cancelled, event.Payload())

			return nil
		})
		if err != nil {
			t.Fatalf("On(orderCancelled): %v", err)
		}

		if err := dispatcher.Publish(t.Context(), events...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		if diff := cmp.Diff([]orderPlaced{{Total: 250}}, placed); diff != "" {
			t.Errorf("orderPlaced handler calls differ (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]orderCancelled{{Reason: "out of stock"}}, cancelled); diff != "" {
			t.Errorf("orderCancelled handler calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-52 chooses by the type of the payload, not by the name of the event", func(t *testing.T) {
		calls := 0
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(context.Context, ddd.Event[orderPlaced]) error {
			calls++

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		if err := dispatcher.Publish(t.Context(), recorded(t, notice{Name: orderPlacedName, Text: "same name, another type"})); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		if calls != 0 {
			t.Errorf("handler called %d times, want 0", calls)
		}
	})

	t.Run("DDD-53 returns ErrForeignEvent for a payload type that is not an event of the dispatcher and subscribes nothing", func(t *testing.T) {
		calls := 0
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(context.Context, ddd.Event[signup]) error {
			calls++

			return nil
		})
		if !errors.Is(err, ddd.ErrForeignEvent) {
			t.Fatalf("On error = %v, want one matching %v", err, ddd.ErrForeignEvent)
		}
		if diff := cmp.Diff("ddd: event is foreign to the dispatcher", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		if err := dispatcher.Publish(t.Context(), placedThenCancelled(t)...); err != nil {
			t.Fatalf("Publish: %v", err)
		}
		if calls != 0 {
			t.Errorf("handler called %d times, want 0", calls)
		}
		if err := dispatcher.Publish(cancelledContext(t), placedThenCancelled(t)...); err != nil {
			t.Errorf("Publish on a cancelled context = %v, want nil: nothing may be subscribed", err)
		}
	})

	t.Run("DDD-53 returns ErrForeignEvent for an interface the dispatcher's event type does not implement and subscribes nothing", func(t *testing.T) {
		calls := 0
		dispatcher := ddd.NewEventDispatcher[notice]()
		err := ddd.On(dispatcher, func(context.Context, ddd.Event[reasoned]) error {
			calls++

			return nil
		})
		if !errors.Is(err, ddd.ErrForeignEvent) {
			t.Fatalf("On error = %v, want one matching %v", err, ddd.ErrForeignEvent)
		}

		if err := dispatcher.Publish(t.Context(), mustEvent(t, notice{Name: orderPlacedName})); err != nil {
			t.Fatalf("Publish: %v", err)
		}
		if calls != 0 {
			t.Errorf("handler called %d times, want 0", calls)
		}
		if err := dispatcher.Publish(cancelledContext(t), mustEvent(t, notice{Name: orderPlacedName})); err != nil {
			t.Errorf("Publish on a cancelled context = %v, want nil: nothing may be subscribed", err)
		}
	})

	t.Run("DDD-53 returns ErrForeignEvent for an interface wider than the dispatcher's event type and subscribes nothing", func(t *testing.T) {
		calls := 0
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(context.Context, ddd.Event[any]) error {
			calls++

			return nil
		})
		if diff := cmp.Diff(ddd.ErrForeignEvent, err, cmpopts.EquateErrors()); diff != "" {
			t.Fatalf("On error differs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("ddd: event is foreign to the dispatcher", err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		if err := dispatcher.Publish(t.Context(), placedThenCancelled(t)...); err != nil {
			t.Fatalf("Publish: %v", err)
		}
		if diff := cmp.Diff(0, calls); diff != "" {
			t.Errorf("handler calls differ (-want +got):\n%s", diff)
		}
		if err := dispatcher.Publish(cancelledContext(t), placedThenCancelled(t)...); err != nil {
			t.Errorf("Publish on a cancelled context = %v, want nil: nothing may be subscribed", err)
		}
	})

	t.Run("DDD-53 accepts the dispatcher's own event type and gives the handler every published event", func(t *testing.T) {
		var got []seen
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderEvent]) error {
			got = append(got, seenOf(event))

			return nil
		})
		if diff := cmp.Diff(nil, err, cmpopts.EquateErrors()); diff != "" {
			t.Fatalf("On error differs (-want +got):\n%s", diff)
		}

		events := placedThenCancelled(t)
		if err := dispatcher.Publish(t.Context(), events...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := make([]seen, 0, len(events))
		for _, event := range events {
			want = append(want, seenOf(event))
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("events received differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-54 returns ErrNilHandler for a nil handler and subscribes nothing", func(t *testing.T) {
		var handle func(context.Context, ddd.Event[orderPlaced]) error
		dispatcher := ddd.NewEventDispatcher[orderEvent]()

		err := ddd.On(dispatcher, handle)
		if !errors.Is(err, ddd.ErrNilHandler) {
			t.Fatalf("On error = %v, want one matching %v", err, ddd.ErrNilHandler)
		}

		if err := dispatcher.Publish(cancelledContext(t), placedThenCancelled(t)...); err != nil {
			t.Errorf("Publish on a cancelled context = %v, want nil: nothing may be subscribed", err)
		}
	})

	t.Run("DDD-54 returns ErrNilHandler for a nil handler of a foreign payload type", func(t *testing.T) {
		var handle func(context.Context, ddd.Event[signup]) error

		err := ddd.On(ddd.NewEventDispatcher[orderEvent](), handle)
		if !errors.Is(err, ddd.ErrNilHandler) {
			t.Fatalf("On error = %v, want one matching %v", err, ddd.ErrNilHandler)
		}
	})

	t.Run("DDD-55 calls the handlers of On and of Subscribe in the order of subscription", func(t *testing.T) {
		var calls []string
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		subscribe := func(name string) {
			err := dispatcher.Subscribe(ddd.EventHandlerFunc[orderEvent](func(_ context.Context, event ddd.Event[orderEvent]) error {
				calls = append(calls, name+":"+event.EventName())

				return nil
			}))
			if err != nil {
				t.Fatalf("Subscribe(%s): %v", name, err)
			}
		}

		subscribe("first")
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderCancelled]) error {
			calls = append(calls, "second:"+event.EventName())

			return nil
		})
		if err != nil {
			t.Fatalf("On(second): %v", err)
		}
		subscribe("third")
		err = ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderPlaced]) error {
			calls = append(calls, "fourth:"+event.EventName())

			return nil
		})
		if err != nil {
			t.Fatalf("On(fourth): %v", err)
		}

		if err := dispatcher.Publish(t.Context(), placedThenCancelled(t)...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := []string{
			"first:" + orderPlacedName,
			"third:" + orderPlacedName,
			"fourth:" + orderPlacedName,
			"first:" + orderCancelledName,
			"second:" + orderCancelledName,
			"third:" + orderCancelledName,
		}
		if diff := cmp.Diff(want, calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-55 returns the error of a handler of On, calls no later handler and delivers no later event", func(t *testing.T) {
		errHandler := errors.New("stock unavailable")
		var calls []string
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderPlaced]) error {
			calls = append(calls, "failing:"+event.EventName())

			return errHandler
		})
		if err != nil {
			t.Fatalf("On(failing): %v", err)
		}
		err = dispatcher.Subscribe(ddd.EventHandlerFunc[orderEvent](func(_ context.Context, event ddd.Event[orderEvent]) error {
			calls = append(calls, "later:"+event.EventName())

			return nil
		}))
		if err != nil {
			t.Fatalf("Subscribe(later): %v", err)
		}
		err = ddd.On(dispatcher, func(_ context.Context, event ddd.Event[orderCancelled]) error {
			calls = append(calls, "last:"+event.EventName())

			return nil
		})
		if err != nil {
			t.Fatalf("On(last): %v", err)
		}

		err = dispatcher.Publish(t.Context(), placedThenCancelled(t)...)
		if !errors.Is(err, errHandler) {
			t.Fatalf("Publish error = %v, want one matching %v", err, errHandler)
		}
		wantMessage := `ddd: handling "` + orderPlacedName + `": stock unavailable`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		if diff := cmp.Diff([]string{"failing:" + orderPlacedName}, calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-55 does not call a handler of On once the context is cancelled", func(t *testing.T) {
		calls := 0
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := ddd.On(dispatcher, func(context.Context, ddd.Event[orderPlaced]) error {
			calls++

			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		err = dispatcher.Publish(cancelledContext(t), placedThenCancelled(t)...)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Publish error = %v, want one matching %v", err, context.Canceled)
		}
		if calls != 0 {
			t.Errorf("handler called %d times, want 0", calls)
		}
	})
}
