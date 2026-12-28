package ddd_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// ledgerEvent is what a ledger records, the event type of the tables of
// the tests.
type ledgerEvent interface {
	ddd.EventNamer
}

// LedgerOpened is the payload of a ledger that was opened.
type LedgerOpened struct {
	Owner string
}

// EventName returns the name of the event.
func (LedgerOpened) EventName() string { return "accounting.LedgerOpened" }

// FundsDeposited is the payload of an amount deposited on a ledger.
type FundsDeposited struct {
	Amount int
}

// EventName returns the name of the event.
func (FundsDeposited) EventName() string { return "accounting.FundsDeposited" }

// amount returns the amount the payload moves.
func (p FundsDeposited) amount() int { return p.Amount }

// LedgerClosed is the payload of a ledger that was closed. No table of the
// tests has an entry for it.
type LedgerClosed struct{}

// EventName returns the name of the event.
func (LedgerClosed) EventName() string { return "accounting.LedgerClosed" }

// movement is what every payload that moves an amount implements.
type movement interface {
	ddd.EventNamer
	amount() int
}

// changeCall is one call of a state change of a ledger, as a test compares
// it.
type changeCall struct {
	Change  string
	Payload ddd.EventNamer
}

// ledger is the aggregate of the tests of the table of state changes. Each
// of its state changes is an unexported method that records its call.
type ledger struct {
	owner   string
	balance int
	calls   []changeCall
}

// opened applies a LedgerOpened.
func (l *ledger) opened(payload LedgerOpened) {
	l.owner = payload.Owner
	l.calls = append(l.calls, changeCall{Change: "opened", Payload: payload})
}

// deposited applies a FundsDeposited.
func (l *ledger) deposited(payload FundsDeposited) {
	l.balance += payload.Amount
	l.calls = append(l.calls, changeCall{Change: "deposited", Payload: payload})
}

// depositedAgain applies a FundsDeposited a second time, which only an
// ambiguous table does.
func (l *ledger) depositedAgain(payload FundsDeposited) {
	l.calls = append(l.calls, changeCall{Change: "depositedAgain", Payload: payload})
}

// moved applies any movement.
func (l *ledger) moved(payload movement) {
	l.calls = append(l.calls, changeCall{Change: "moved", Payload: payload})
}

// unset is a state change of a ledger that was never set.
var unset func(*ledger, FundsDeposited)

var (
	// ledgerStateChanges is the table of a ledger: one state change per payload
	// type.
	ledgerStateChanges = ddd.NewStateChanges[ledgerEvent](
		ddd.Apply((*ledger).opened),
		ddd.Apply((*ledger).deposited),
	)

	// duplicateStateChanges holds two entries of the payload type
	// FundsDeposited.
	duplicateStateChanges = ddd.NewStateChanges[ledgerEvent](
		ddd.Apply((*ledger).opened),
		ddd.Apply((*ledger).deposited),
		ddd.Apply((*ledger).depositedAgain),
	)

	// overlappingStateChanges holds an entry of the interface movement and an
	// entry of FundsDeposited, which implements it.
	overlappingStateChanges = ddd.NewStateChanges[ledgerEvent](
		ddd.Apply((*ledger).opened),
		ddd.Apply((*ledger).moved),
		ddd.Apply((*ledger).deposited),
	)

	// movementStateChanges holds one entry of the interface movement.
	movementStateChanges = ddd.NewStateChanges[ledgerEvent](
		ddd.Apply((*ledger).moved),
	)

	// unsetStateChanges holds an entry built with a nil function among valid
	// ones.
	unsetStateChanges = ddd.NewStateChanges[ledgerEvent](
		ddd.Apply((*ledger).opened),
		ddd.Apply(unset),
	)
)

// heldPayloadEvent is an event, as a store or an adapter may supply one,
// whose Payload returns payload as it is, nil included. Every other method
// is the one of the embedded event.
type heldPayloadEvent struct {
	ddd.Event[ledgerEvent]

	payload ledgerEvent
}

// Payload returns the payload the event holds.
func (e heldPayloadEvent) Payload() ledgerEvent { return e.payload }

// ledgerEventOf returns the event that carries payload, and fails the test
// when it cannot be created.
func ledgerEventOf(t *testing.T, payload ledgerEvent) ddd.Event[ledgerEvent] {
	t.Helper()

	event, err := ddd.NewEvent(payload)
	if err != nil {
		t.Fatalf("NewEvent(%T) returned %v, want nil", payload, err)
	}

	return event
}

// holding returns an event whose Payload returns payload, nil included.
func holding(t *testing.T, payload ledgerEvent) ddd.Event[ledgerEvent] {
	t.Helper()

	return heldPayloadEvent{Event: ledgerEventOf(t, LedgerClosed{}), payload: payload}
}

// noCall fails the test when a state change of l was called.
func noCall(t *testing.T, l *ledger) {
	t.Helper()

	if len(l.calls) != 0 {
		t.Errorf("state changes applied: %+v, want none", l.calls)
	}
}

// failsNamed fails the test unless err matches target and its message
// holds name.
func failsNamed(t *testing.T, err, target error, name string) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("Apply returned %v, want an error matching %v", err, target)
	}
	if !strings.Contains(err.Error(), name) {
		t.Errorf("Apply returned %q, want a message that contains the event name %q", err, name)
	}
}

func TestStateChanges(t *testing.T) {
	t.Run("DDD-63 applies the one state change that accepts the payload, once, with that aggregate and payload", func(t *testing.T) {
		l := &ledger{}

		if err := ledgerStateChanges.Apply(l, ledgerEventOf(t, LedgerOpened{Owner: "ada"})); err != nil {
			t.Fatalf("Apply(LedgerOpened) returned %v, want nil", err)
		}
		if err := ledgerStateChanges.Apply(l, ledgerEventOf(t, FundsDeposited{Amount: 30})); err != nil {
			t.Fatalf("Apply(FundsDeposited) returned %v, want nil", err)
		}

		want := []changeCall{
			{Change: "opened", Payload: LedgerOpened{Owner: "ada"}},
			{Change: "deposited", Payload: FundsDeposited{Amount: 30}},
		}
		if diff := cmp.Diff(want, l.calls); diff != "" {
			t.Errorf("state change calls (-want +got):\n%s", diff)
		}
		if l.owner != "ada" || l.balance != 30 {
			t.Errorf("ledger has owner %q and balance %d, want %q and 30", l.owner, l.balance, "ada")
		}
	})

	t.Run("DDD-63 an entry of an interface type applies a payload that implements it", func(t *testing.T) {
		l := &ledger{}

		if err := movementStateChanges.Apply(l, ledgerEventOf(t, FundsDeposited{Amount: 5})); err != nil {
			t.Fatalf("Apply returned %v, want nil", err)
		}

		want := []changeCall{{Change: "moved", Payload: FundsDeposited{Amount: 5}}}
		if diff := cmp.Diff(want, l.calls); diff != "" {
			t.Errorf("state change calls (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-63 the table keeps the entries it was built with when the slice given changes", func(t *testing.T) {
		entries := []ddd.StateChange[*ledger]{ddd.Apply((*ledger).opened)}
		table := ddd.NewStateChanges[ledgerEvent](entries...)
		entries[0] = ddd.Apply((*ledger).deposited)
		l := &ledger{}

		if err := table.Apply(l, ledgerEventOf(t, LedgerOpened{Owner: "ada"})); err != nil {
			t.Fatalf("Apply returned %v, want nil", err)
		}
		if l.owner != "ada" {
			t.Errorf("ledger has owner %q, want %q", l.owner, "ada")
		}
	})

	t.Run("DDD-64 a payload no entry accepts fails with ErrUnappliedEvent and its event name, and no state change is applied", func(t *testing.T) {
		l := &ledger{}

		err := ledgerStateChanges.Apply(l, ledgerEventOf(t, LedgerClosed{}))

		failsNamed(t, err, ddd.ErrUnappliedEvent, "accounting.LedgerClosed")
		noCall(t, l)
	})

	t.Run("DDD-64 the zero table accepts no payload", func(t *testing.T) {
		var table ddd.StateChanges[ledgerEvent, *ledger]
		l := &ledger{}

		err := table.Apply(l, ledgerEventOf(t, LedgerOpened{Owner: "ada"}))

		failsNamed(t, err, ddd.ErrUnappliedEvent, "accounting.LedgerOpened")
		noCall(t, l)
	})

	t.Run("DDD-65 two entries of the payload's type fail with ErrAmbiguousStateChange and its event name, and no state change is applied", func(t *testing.T) {
		l := &ledger{}

		err := duplicateStateChanges.Apply(l, ledgerEventOf(t, FundsDeposited{Amount: 30}))

		failsNamed(t, err, ddd.ErrAmbiguousStateChange, "accounting.FundsDeposited")
		noCall(t, l)
	})

	t.Run("DDD-65 an entry of an interface type and an entry of a payload type that implements it fail with ErrAmbiguousStateChange, and no state change is applied", func(t *testing.T) {
		l := &ledger{}

		err := overlappingStateChanges.Apply(l, ledgerEventOf(t, FundsDeposited{Amount: 30}))

		failsNamed(t, err, ddd.ErrAmbiguousStateChange, "accounting.FundsDeposited")
		noCall(t, l)
	})

	t.Run("DDD-65 a payload accepted by one entry of an ambiguous table is applied", func(t *testing.T) {
		l := &ledger{}

		if err := overlappingStateChanges.Apply(l, ledgerEventOf(t, LedgerOpened{Owner: "ada"})); err != nil {
			t.Fatalf("Apply returned %v, want nil", err)
		}
		if l.owner != "ada" {
			t.Errorf("ledger has owner %q, want %q", l.owner, "ada")
		}
	})

	t.Run("DDD-66 a nil payload fails with ErrNilPayload and no state change is applied", func(t *testing.T) {
		l := &ledger{}

		err := ledgerStateChanges.Apply(l, holding(t, nil))

		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("Apply of a nil payload returned %v, want an error matching ErrNilPayload", err)
		}
		noCall(t, l)
	})

	t.Run("DDD-66 a nil event and a nil pointer held as the event fail with ErrNilPayload, and no state change is applied", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			event ddd.Event[ledgerEvent]
		}{
			{name: "nil interface", event: nil},
			{name: "nil pointer", event: (*heldPayloadEvent)(nil)},
		} {
			l := &ledger{}

			err := ledgerStateChanges.Apply(l, c.event)

			if !errors.Is(err, ddd.ErrNilPayload) {
				t.Errorf("%s: Apply returned %v, want an error matching ErrNilPayload", c.name, err)
			}
			noCall(t, l)
		}
	})

	t.Run("DDD-66 a nil pointer held as the payload fails with ErrNilPayload before its EventName is called, and no state change is applied", func(t *testing.T) {
		l := &ledger{}

		// EventName of FundsDeposited has a value receiver, so calling it
		// on the nil pointer would panic.
		err := movementStateChanges.Apply(l, holding(t, (*FundsDeposited)(nil)))

		if !errors.Is(err, ddd.ErrNilPayload) {
			t.Errorf("Apply((*FundsDeposited)(nil)) returned %v, want an error matching ErrNilPayload", err)
		}
		noCall(t, l)
	})

	t.Run("DDD-67 an entry built with a nil function fails with ErrNilStateChange for every payload, and no state change is applied", func(t *testing.T) {
		payloads := []ledgerEvent{
			LedgerOpened{Owner: "ada"},
			FundsDeposited{Amount: 30},
			LedgerClosed{},
		}

		for _, payload := range payloads {
			l := &ledger{}

			err := unsetStateChanges.Apply(l, ledgerEventOf(t, payload))

			if !errors.Is(err, ddd.ErrNilStateChange) {
				t.Errorf("Apply(%T) returned %v, want an error matching ErrNilStateChange", payload, err)
			}
			noCall(t, l)
		}
	})

	t.Run("DDD-67 a zero StateChange in the table fails with ErrNilStateChange, and no state change is applied", func(t *testing.T) {
		table := ddd.NewStateChanges[ledgerEvent](ddd.Apply((*ledger).opened), ddd.StateChange[*ledger]{})
		l := &ledger{}

		err := table.Apply(l, ledgerEventOf(t, LedgerOpened{Owner: "ada"}))

		if !errors.Is(err, ddd.ErrNilStateChange) {
			t.Errorf("Apply returned %v, want an error matching ErrNilStateChange", err)
		}
		noCall(t, l)
	})
}
