package ddd_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// recorder keeps, in the order of the calls, which handler received which
// event.
type recorder struct {
	calls []string
}

// handler returns an event handler that records "<name>:<event name>" and
// returns err.
func (r *recorder) handler(name string, err error) ddd.EventHandler[notice] {
	return ddd.EventHandlerFunc[notice](func(_ context.Context, event ddd.Event[notice]) error {
		r.calls = append(r.calls, name+":"+event.EventName())
		return err
	})
}

// tally counts, under its own mutex, how many times it received each
// event, by event ID.
type tally struct {
	mu       sync.Mutex
	received map[string]int
}

// HandleEvent counts one more delivery of event.
func (c *tally) HandleEvent(_ context.Context, event ddd.Event[notice]) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.received == nil {
		c.received = make(map[string]int)
	}
	c.received[event.ID()]++

	return nil
}

// counts returns a copy of the deliveries counted so far.
func (c *tally) counts() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()

	counts := make(map[string]int, len(c.received))
	maps.Copy(counts, c.received)

	return counts
}

// projection is a handler with a pointer receiver, so that a nil
// *projection is a nil pointer held as a handler.
type projection struct {
	handled int
}

// HandleEvent counts the event.
func (p *projection) HandleEvent(context.Context, ddd.Event[notice]) error {
	p.handled++
	return nil
}

// storedEvent is an event implemented outside the package with pointer
// receivers, so that a nil *storedEvent is a nil pointer held as an event.
type storedEvent struct {
	name string
}

// ID returns no identifier.
func (e *storedEvent) ID() string { return "" }

// EventName returns the name of the event.
func (e *storedEvent) EventName() string { return e.name }

// Payload returns no payload.
func (e *storedEvent) Payload() notice { return notice{} }

// Metadata returns empty metadata.
func (e *storedEvent) Metadata() ddd.Metadata { return ddd.Metadata{} }

// OccurredAt returns the zero instant.
func (e *storedEvent) OccurredAt() time.Time { return time.Time{} }

// AggregateName returns no aggregate name.
func (e *storedEvent) AggregateName() string { return "" }

// AggregateID returns no aggregate ID.
func (e *storedEvent) AggregateID() string { return "" }

func TestEventDispatcher(t *testing.T) {
	t.Run("DDD-19 calls every unfiltered handler once per event, in order", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		for _, name := range []string{"first", "second", "third"} {
			if err := dispatcher.Subscribe(rec.handler(name, nil)); err != nil {
				t.Fatalf("Subscribe(%s): %v", name, err)
			}
		}

		err := dispatcher.Publish(
			context.Background(),
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := []string{
			"first:" + orderPlacedName,
			"second:" + orderPlacedName,
			"third:" + orderPlacedName,
			"first:" + orderCancelledName,
			"second:" + orderCancelledName,
			"third:" + orderCancelledName,
		}
		if diff := cmp.Diff(want, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-20 calls a handler subscribed with names only for those names", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("named", nil), orderPlacedName, orderShippedName); err != nil {
			t.Fatalf("Subscribe(named): %v", err)
		}
		if err := dispatcher.Subscribe(rec.handler("all", nil)); err != nil {
			t.Fatalf("Subscribe(all): %v", err)
		}

		err := dispatcher.Publish(
			context.Background(),
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
			mustEvent(t, notice{Name: orderShippedName, Text: "42"}),
		)
		if err != nil {
			t.Fatalf("Publish: %v", err)
		}

		want := []string{
			"named:" + orderPlacedName,
			"all:" + orderPlacedName,
			"all:" + orderCancelledName,
			"named:" + orderShippedName,
			"all:" + orderShippedName,
		}
		if diff := cmp.Diff(want, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-21 returns the handler's error, calls no later handler and delivers no later event", func(t *testing.T) {
		errHandler := errors.New("projection unavailable")
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", nil)); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}
		if err := dispatcher.Subscribe(rec.handler("failing", errHandler)); err != nil {
			t.Fatalf("Subscribe(failing): %v", err)
		}
		if err := dispatcher.Subscribe(rec.handler("third", nil)); err != nil {
			t.Fatalf("Subscribe(third): %v", err)
		}

		err := dispatcher.Publish(
			context.Background(),
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if !errors.Is(err, errHandler) {
			t.Fatalf("Publish error = %v, want one matching %v", err, errHandler)
		}
		wantMessage := `ddd: handling "` + orderPlacedName + `": projection unavailable`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		want := []string{
			"first:" + orderPlacedName,
			"failing:" + orderPlacedName,
		}
		if diff := cmp.Diff(want, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-22 delivers each event to every handler subscribed before its publish, under concurrent subscribes", func(t *testing.T) {
		const (
			early               = 8
			publishers          = 8
			eventsPerPublisher  = 100
			subscribers         = 8
			subscribesPerWorker = 50
		)

		dispatcher := &ddd.EventDispatcher[notice]{}

		earlyHandlers := make([]*tally, early)
		for i := range earlyHandlers {
			earlyHandlers[i] = &tally{}
			if err := dispatcher.Subscribe(earlyHandlers[i]); err != nil {
				t.Fatalf("Subscribe(early %d): %v", i, err)
			}
		}

		published := make([][]ddd.Event[notice], publishers)
		want := make(map[string]int)
		for p := range published {
			for n := range eventsPerPublisher {
				event := mustEvent(t, notice{Name: orderPlacedName, Text: fmt.Sprintf("%d-%d", p, n)})
				published[p] = append(published[p], event)
				want[event.ID()] = 1
			}
		}

		lateHandlers := make([][]*tally, subscribers)
		start := make(chan struct{})
		var wg sync.WaitGroup

		for s := range subscribers {
			lateHandlers[s] = make([]*tally, subscribesPerWorker)
			wg.Go(func() {
				<-start

				for n := range subscribesPerWorker {
					lateHandlers[s][n] = &tally{}
					if err := dispatcher.Subscribe(lateHandlers[s][n]); err != nil {
						t.Errorf("Subscribe(late %d-%d): %v", s, n, err)
					}
				}
			})
		}

		for p := range publishers {
			wg.Go(func() {
				<-start

				for _, event := range published[p] {
					if err := dispatcher.Publish(context.Background(), event); err != nil {
						t.Errorf("Publish(%v): %v", event.Payload(), err)
					}
				}
			})
		}

		close(start)
		wg.Wait()

		for i, handler := range earlyHandlers {
			if diff := cmp.Diff(want, handler.counts()); diff != "" {
				t.Errorf("deliveries to early handler %d differ (-want +got):\n%s", i, diff)
			}
		}

		for s, worker := range lateHandlers {
			for n, handler := range worker {
				for id, times := range handler.counts() {
					if times != 1 || want[id] != 1 {
						t.Errorf("late handler %d-%d received event %s %d times, want a published event at most once", s, n, id, times)
					}
				}
			}
		}

		after := mustEvent(t, notice{Name: orderShippedName, Text: "after"})
		if err := dispatcher.Publish(context.Background(), after); err != nil {
			t.Fatalf("Publish(after): %v", err)
		}
		for s, worker := range lateHandlers {
			for n, handler := range worker {
				if got := handler.counts()[after.ID()]; got != 1 {
					t.Errorf("late handler %d-%d received the event published after it %d times, want 1", s, n, got)
				}
			}
		}
	})

	t.Run("DDD-23 returns nil when published with no event", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", errors.New("must not be called"))); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}

		if err := dispatcher.Publish(context.Background()); err != nil {
			t.Errorf("Publish error = %v, want nil", err)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-23 returns nil when the dispatcher has no handler", func(t *testing.T) {
		dispatcher := ddd.NewEventDispatcher[notice]()

		err := dispatcher.Publish(
			context.Background(),
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if err != nil {
			t.Errorf("Publish error = %v, want nil", err)
		}
	})

	t.Run("DDD-23 returns nil when published with no event on a cancelled context", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", errors.New("must not be called"))); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		if err := dispatcher.Publish(ctx); err != nil {
			t.Errorf("Publish error = %v, want nil", err)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-23 returns nil when the dispatcher has no handler and the context is cancelled", func(t *testing.T) {
		dispatcher := ddd.NewEventDispatcher[notice]()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if err != nil {
			t.Errorf("Publish error = %v, want nil", err)
		}
	})

	t.Run("DDD-23 returns nil when no handler is subscribed to the events and the context is cancelled", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("shipped", nil), orderShippedName); err != nil {
			t.Fatalf("Subscribe(shipped): %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if err != nil {
			t.Errorf("Publish error = %v, want nil", err)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-24 refuses a nil handler and subscribes nothing", func(t *testing.T) {
		var (
			nilInterface ddd.EventHandler[notice]
			nilFunc      ddd.EventHandlerFunc[notice]
			nilPointer   *projection
		)
		dispatcher := ddd.NewEventDispatcher[notice]()

		for name, handler := range map[string]ddd.EventHandler[notice]{
			"nil interface": nilInterface,
			"nil func":      nilFunc,
			"nil pointer":   nilPointer,
		} {
			if err := dispatcher.Subscribe(handler); !errors.Is(err, ddd.ErrNilHandler) {
				t.Errorf("Subscribe(%s) error = %v, want one matching %v", name, err, ddd.ErrNilHandler)
			}
			if err := dispatcher.Subscribe(handler, orderPlacedName); !errors.Is(err, ddd.ErrNilHandler) {
				t.Errorf("Subscribe(%s, name) error = %v, want one matching %v", name, err, ddd.ErrNilHandler)
			}
		}

		if err := dispatcher.Publish(context.Background(), mustEvent(t, notice{Name: orderPlacedName, Text: "42"})); err != nil {
			t.Errorf("Publish after the refused handlers: error = %v, want nil", err)
		}

		rec := &recorder{}
		if err := dispatcher.Subscribe(rec.handler("valid", nil)); err != nil {
			t.Fatalf("Subscribe(valid): %v", err)
		}
		if err := dispatcher.Publish(context.Background(), mustEvent(t, notice{Name: orderCancelledName, Text: "42"})); err != nil {
			t.Errorf("Publish: error = %v, want nil", err)
		}
		if diff := cmp.Diff([]string{"valid:" + orderCancelledName}, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-25 a handler subscribes and publishes on its own dispatcher without deadlock", func(t *testing.T) {
		const nestedName = "ordering.OrderAudited"

		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		nested := mustEvent(t, notice{Name: nestedName, Text: "42"})
		placed := mustEvent(t, notice{Name: orderPlacedName, Text: "42"})
		cancelled := mustEvent(t, notice{Name: orderCancelledName, Text: "42"})
		shipped := mustEvent(t, notice{Name: orderShippedName, Text: "42"})

		reentrant := ddd.EventHandlerFunc[notice](func(ctx context.Context, event ddd.Event[notice]) error {
			rec.calls = append(rec.calls, "reentrant:"+event.EventName())
			if event.EventName() != orderPlacedName {
				return nil
			}
			if err := dispatcher.Subscribe(rec.handler("late", nil)); err != nil {
				return err
			}

			return dispatcher.Publish(ctx, nested)
		})
		if err := dispatcher.Subscribe(reentrant); err != nil {
			t.Fatalf("Subscribe(reentrant): %v", err)
		}

		done := make(chan error, 1)
		go func() {
			err := dispatcher.Publish(context.Background(), placed, cancelled)
			if err == nil {
				err = dispatcher.Publish(context.Background(), shipped)
			}
			done <- err
		}()

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Publish: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Publish did not return: a handler that subscribes or publishes deadlocks the dispatcher")
		}

		want := []string{
			"reentrant:" + orderPlacedName,
			"reentrant:" + nestedName,
			"late:" + nestedName,
			"reentrant:" + orderCancelledName,
			"reentrant:" + orderShippedName,
			"late:" + orderShippedName,
		}
		if diff := cmp.Diff(want, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-26 delivers the uncommitted events of an aggregate, spread into one publish on a dispatcher of its event type", func(t *testing.T) {
		placed := newOrder(orderID)
		if _, err := placed.place(10); err != nil {
			t.Fatalf("place: %v", err)
		}
		if _, err := placed.cancel("out of stock"); err != nil {
			t.Fatalf("cancel: %v", err)
		}

		var delivered []ddd.Event[orderEvent]
		dispatcher := ddd.NewEventDispatcher[orderEvent]()
		err := dispatcher.Subscribe(ddd.EventHandlerFunc[orderEvent](func(_ context.Context, event ddd.Event[orderEvent]) error {
			delivered = append(delivered, event)
			return nil
		}))
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		uncommitted := placed.UncommittedEvents()
		if err := dispatcher.Publish(context.Background(), placed.UncommittedEvents()...); err != nil {
			t.Fatalf("Publish: %v", err)
		}

		got := namesAndPayloads(delivered)
		for _, event := range delivered {
			if event.AggregateID() != orderID {
				t.Errorf("AggregateID() of %s = %q, want %q", event.EventName(), event.AggregateID(), orderID)
			}
			if event.AggregateName() != orderName {
				t.Errorf("AggregateName() of %s = %q, want %q", event.EventName(), event.AggregateName(), orderName)
			}
		}

		want := []recorded{
			{Name: orderPlacedName, Payload: orderPlaced{Total: 10}},
			{Name: orderCancelledName, Payload: orderCancelled{Reason: "out of stock"}},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("delivered events differ (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(eventIDs(uncommitted), eventIDs(delivered)); diff != "" {
			t.Errorf("IDs of the delivered events (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-45 refuses a nil event and calls no handler", func(t *testing.T) {
		var (
			nilInterface ddd.Event[notice]
			nilPointer   *storedEvent
		)

		for name, nilEvent := range map[string]ddd.Event[notice]{
			"nil interface": nilInterface,
			"nil pointer":   nilPointer,
		} {
			rec := &recorder{}
			dispatcher := ddd.NewEventDispatcher[notice]()
			if err := dispatcher.Subscribe(rec.handler("all", nil)); err != nil {
				t.Fatalf("%s: Subscribe: %v", name, err)
			}

			err := dispatcher.Publish(
				context.Background(),
				mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
				&storedEvent{name: orderShippedName},
				nilEvent,
				mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
			)
			if !errors.Is(err, ddd.ErrNilEvent) {
				t.Errorf("%s: Publish error = %v, want one matching %v", name, err, ddd.ErrNilEvent)
			}
			if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
				t.Errorf("%s: calls differ (-want +got):\n%s", name, diff)
			}

			if err := dispatcher.Publish(context.Background(), nilEvent); !errors.Is(err, ddd.ErrNilEvent) {
				t.Errorf("%s: Publish of the nil event alone: error = %v, want one matching %v", name, err, ddd.ErrNilEvent)
			}

			if err := dispatcher.Publish(context.Background(), &storedEvent{name: orderShippedName}); err != nil {
				t.Errorf("%s: Publish of a valid event afterwards: error = %v, want nil", name, err)
			}
			if diff := cmp.Diff([]string{"all:" + orderShippedName}, rec.calls); diff != "" {
				t.Errorf("%s: calls after a valid publish differ (-want +got):\n%s", name, diff)
			}
		}
	})

	t.Run("DDD-45 refuses a nil event before it reads a cancelled context", func(t *testing.T) {
		var nilEvent ddd.Event[notice]

		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("all", nil)); err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := dispatcher.Publish(ctx, mustEvent(t, notice{Name: orderPlacedName, Text: "42"}), nilEvent)
		if !errors.Is(err, ddd.ErrNilEvent) {
			t.Errorf("Publish error = %v, want one matching %v", err, ddd.ErrNilEvent)
		}
		if errors.Is(err, context.Canceled) {
			t.Errorf("Publish error = %v, want none matching %v", err, context.Canceled)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-46 calls no handler and returns the context's error when the context is already cancelled", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", nil)); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}
		if err := dispatcher.Subscribe(rec.handler("second", nil)); err != nil {
			t.Fatalf("Subscribe(second): %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Publish error = %v, want one matching %v", err, context.Canceled)
		}
		wantMessage := `ddd: publishing "` + orderPlacedName + `": context canceled`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-46 calls no handler and returns the context's error when the deadline has passed", func(t *testing.T) {
		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", nil)); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}

		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Publish error = %v, want one matching %v", err, context.DeadlineExceeded)
		}
		wantMessage := `ddd: publishing "` + orderPlacedName + `": context deadline exceeded`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string(nil), rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-46 a handler that cancels the context stops the publish before the next handler", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()

		cancelling := ddd.EventHandlerFunc[notice](func(_ context.Context, event ddd.Event[notice]) error {
			rec.calls = append(rec.calls, "cancelling:"+event.EventName())
			cancel()

			return nil
		})
		if err := dispatcher.Subscribe(rec.handler("first", nil)); err != nil {
			t.Fatalf("Subscribe(first): %v", err)
		}
		if err := dispatcher.Subscribe(cancelling); err != nil {
			t.Fatalf("Subscribe(cancelling): %v", err)
		}
		if err := dispatcher.Subscribe(rec.handler("third", nil)); err != nil {
			t.Fatalf("Subscribe(third): %v", err)
		}

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Publish error = %v, want one matching %v", err, context.Canceled)
		}
		wantMessage := `ddd: publishing "` + orderPlacedName + `": context canceled`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}

		want := []string{
			"first:" + orderPlacedName,
			"cancelling:" + orderPlacedName,
		}
		if diff := cmp.Diff(want, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-46 a handler that cancels the context after the last handler stops the publish before the next event", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()

		cancelling := ddd.EventHandlerFunc[notice](func(_ context.Context, event ddd.Event[notice]) error {
			rec.calls = append(rec.calls, "cancelling:"+event.EventName())
			cancel()

			return nil
		})
		if err := dispatcher.Subscribe(cancelling); err != nil {
			t.Fatalf("Subscribe(cancelling): %v", err)
		}

		err := dispatcher.Publish(
			ctx,
			mustEvent(t, notice{Name: orderPlacedName, Text: "42"}),
			mustEvent(t, notice{Name: orderCancelledName, Text: "42"}),
		)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Publish error = %v, want one matching %v", err, context.Canceled)
		}
		wantMessage := `ddd: publishing "` + orderCancelledName + `": context canceled`
		if diff := cmp.Diff(wantMessage, err.Error()); diff != "" {
			t.Errorf("message differs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"cancelling:" + orderPlacedName}, rec.calls); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-69 a nil context is refused and no handler is called", func(t *testing.T) {
		var ctx context.Context

		var received []context.Context
		dispatcher := ddd.NewEventDispatcher[notice]()
		err := dispatcher.Subscribe(ddd.EventHandlerFunc[notice](func(ctx context.Context, _ ddd.Event[notice]) error {
			received = append(received, ctx)
			return nil
		}))
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		err = dispatcher.Publish(ctx, mustEvent(t, notice{Name: orderPlacedName, Text: "42"}))
		if !errors.Is(err, ddd.ErrNilContext) {
			t.Errorf("Publish error = %v, want one matching %v", err, ddd.ErrNilContext)
		}
		if len(received) != 0 {
			t.Errorf("the handler was called %d times, want 0", len(received))
		}
	})

	t.Run("DDD-69 a nil context is refused when no event is given", func(t *testing.T) {
		var ctx context.Context

		rec := &recorder{}
		dispatcher := ddd.NewEventDispatcher[notice]()
		if err := dispatcher.Subscribe(rec.handler("first", nil)); err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		err := dispatcher.Publish(ctx)
		if !errors.Is(err, ddd.ErrNilContext) {
			t.Errorf("Publish error = %v, want one matching %v", err, ddd.ErrNilContext)
		}
		if len(rec.calls) != 0 {
			t.Errorf("calls = %v, want none", rec.calls)
		}
	})

	t.Run("DDD-69 a nil context is refused by a dispatcher with no handler", func(t *testing.T) {
		var ctx context.Context

		var dispatcher ddd.EventDispatcher[notice]
		err := dispatcher.Publish(ctx, mustEvent(t, notice{Name: orderPlacedName, Text: "42"}))
		if !errors.Is(err, ddd.ErrNilContext) {
			t.Errorf("Publish error = %v, want one matching %v", err, ddd.ErrNilContext)
		}
	})

	t.Run("DDD-69 a nil context is refused before a handler subscribed with On", func(t *testing.T) {
		var ctx context.Context

		var received []string
		dispatcher := ddd.NewEventDispatcher[notice]()
		err := ddd.On(dispatcher, func(_ context.Context, event ddd.Event[notice]) error {
			received = append(received, event.EventName())
			return nil
		})
		if err != nil {
			t.Fatalf("On: %v", err)
		}

		err = dispatcher.Publish(ctx, mustEvent(t, notice{Name: orderPlacedName, Text: "42"}))
		if !errors.Is(err, ddd.ErrNilContext) {
			t.Errorf("Publish error = %v, want one matching %v", err, ddd.ErrNilContext)
		}
		if len(received) != 0 {
			t.Errorf("the handler was called with %v, want no call", received)
		}
	})
}
