package ddd_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// traceKey is the key of the value the handler tests put in the context.
type traceKey struct{}

// received is what a handler function was called with.
type received struct {
	Trace   any
	Command string
}

func TestHandler(t *testing.T) {
	t.Run("DDD-28 calls the function with the same context and command and returns its result", func(t *testing.T) {
		var got []received
		var handler ddd.Handler[string, int] = ddd.HandlerFunc[string, int](
			func(ctx context.Context, command string) (int, error) {
				got = append(got, received{Trace: ctx.Value(traceKey{}), Command: command})
				return len(command), nil
			},
		)
		ctx := context.WithValue(context.Background(), traceKey{}, "trace-1")

		result, err := handler.Handle(ctx, "place order")
		if err != nil {
			t.Fatalf("Handle error = %v, want nil", err)
		}
		if diff := cmp.Diff(11, result); diff != "" {
			t.Errorf("result differs (-want +got):\n%s", diff)
		}
		want := []received{{Trace: "trace-1", Command: "place order"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-28 returns the function's result and error unchanged when it fails", func(t *testing.T) {
		errRefused := errors.New("order refused")
		var got []received
		var handler ddd.Handler[string, int] = ddd.HandlerFunc[string, int](
			func(ctx context.Context, command string) (int, error) {
				got = append(got, received{Trace: ctx.Value(traceKey{}), Command: command})
				return 7, errRefused
			},
		)
		ctx := context.WithValue(context.Background(), traceKey{}, "trace-2")

		result, err := handler.Handle(ctx, "cancel order")
		if !errors.Is(err, errRefused) {
			t.Errorf("Handle error = %v, want one matching %q", err, errRefused)
		}
		if wrapped := errors.Unwrap(err); wrapped != nil {
			t.Errorf("Handle error = %#v wraps %#v, want the function's error unwrapped", err, wrapped)
		}
		if diff := cmp.Diff(errRefused.Error(), err.Error()); diff != "" {
			t.Errorf("error message differs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(7, result); diff != "" {
			t.Errorf("result differs (-want +got):\n%s", diff)
		}
		want := []received{{Trace: "trace-2", Command: "cancel order"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("calls differ (-want +got):\n%s", diff)
		}
	})
}
