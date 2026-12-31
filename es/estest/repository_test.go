package estest_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
)

// The domain of the account, written as the domain package of a product
// is: it imports nothing of the foundation.

// accountEvent is a fact of an account, sealed by its unexported evolve.
type accountEvent interface {
	EventName() string
	evolve(a *account)
}

// opened is the fact that an owner opened the account.
type opened struct {
	Owner string
}

func (opened) EventName() string { return "banking.Opened" }

func (f opened) evolve(a *account) { a.owner = f.Owner }

// deposited is the fact that an amount was deposited.
type deposited struct {
	Amount int
}

func (deposited) EventName() string { return "banking.Deposited" }

func (f deposited) evolve(a *account) { a.balance += f.Amount }

// account is the aggregate of these tests.
type account struct {
	id      string
	owner   string
	balance int
}

func newAccount(id string) *account { return &account{id: id} }

// Evolve applies a fact decided before.
func (a *account) Evolve(fact accountEvent) { fact.evolve(a) }

// open applies and returns the fact that owner opened the account.
func (a *account) open(owner string) accountEvent {
	fact := opened{Owner: owner}
	fact.evolve(a)

	return fact
}

// deposit applies and returns the fact that amount was deposited.
func (a *account) deposit(amount int) accountEvent {
	fact := deposited{Amount: amount}
	fact.evolve(a)

	return fact
}

// recorder is a testing.TB that records the failures and the cleanups
// instead of failing the test. Only the methods it overrides may be
// called: the embedded testing.TB is nil.
type recorder struct {
	testing.TB

	mu       sync.Mutex
	failures []string
	cleanups []func()
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatal(args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.failures = append(r.failures, fmt.Sprint(args...))
}

func (r *recorder) Cleanup(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cleanups = append(r.cleanups, f)
}

// failed returns a copy of the failures recorded so far.
func (r *recorder) failed() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.failures...)
}

// end runs the recorded cleanups, the last first, as a test does when it
// ends.
func (r *recorder) end() {
	r.mu.Lock()
	cleanups := r.cleanups
	r.mu.Unlock()

	for i := len(cleanups) - 1; i >= 0; i-- {
		cleanups[i]()
	}
}

func newRecordedRepository(t *testing.T) (*recorder, es.AggregateRepository[*account, accountEvent]) {
	t.Helper()

	fake := &recorder{}
	repository := estest.NewRepository[*account, accountEvent](fake, "account", newAccount)
	if repository == nil {
		t.Fatalf("NewRepository returned nil; failures: %v", fake.failed())
	}

	return fake, repository
}

// handle runs one command on the account a-1 as a handler does: load,
// apply one fact, save.
func handle(t *testing.T, repository es.AggregateRepository[*account, accountEvent], decide func(*account) accountEvent) {
	t.Helper()

	ctx := t.Context()

	aggregate, revision, err := repository.Load(ctx, "a-1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if _, err := repository.Save(ctx, revision, decide(aggregate)); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// open runs the command that opens the account id, as a handler does,
// from a goroutine of its own: a failure is reported with Errorf.
func open(t *testing.T, repository es.AggregateRepository[*account, accountEvent], id string) {
	t.Helper()

	aggregate, revision, err := repository.Load(t.Context(), id)
	if err != nil {
		t.Errorf("Load %s: %v", id, err)

		return
	}

	if _, err := repository.Save(t.Context(), revision, aggregate.open(id)); err != nil {
		t.Errorf("Save %s: %v", id, err)
	}
}

func TestNewRepository(t *testing.T) {
	t.Run("ES-23 a handler that applies and saves each fact leaves the test passing", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)

		handle(t, repository, func(a *account) accountEvent { return a.open("ada") })
		handle(t, repository, func(a *account) accountEvent { return a.deposit(10) })
		handle(t, repository, func(a *account) accountEvent { return a.deposit(5) })
		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-23 an aggregate loaded only to be read leaves the test passing", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)

		handle(t, repository, func(a *account) accountEvent { return a.open("ada") })

		if _, _, err := repository.Load(t.Context(), "a-1"); err != nil {
			t.Fatalf("Load: %v", err)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-23 a fact applied whose Save returned ErrConflict leaves the test passing", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)
		ctx := t.Context()

		handle(t, repository, func(a *account) accountEvent { return a.open("ada") })

		first, firstRevision, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("first Load: %v", err)
		}

		second, secondRevision, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("second Load: %v", err)
		}

		if _, err := repository.Save(ctx, firstRevision, first.deposit(10)); err != nil {
			t.Fatalf("first Save: %v", err)
		}

		if _, err := repository.Save(ctx, secondRevision, second.deposit(20)); !errors.Is(err, es.ErrConflict) {
			t.Fatalf("second Save returned %v, want an error matching es.ErrConflict", err)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-23 handlers of several streams that run at once leave the test passing", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)

		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() { open(t, repository, fmt.Sprintf("a-%d", i)) })
		}
		wg.Wait()
		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("ES-17 a Save after a fact applied and not saved fails with the difference", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)
		ctx := t.Context()

		aggregate, revision, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		aggregate.open("ada")

		if _, err := repository.Save(ctx, revision, aggregate.deposit(10)); err != nil {
			t.Fatalf("Save: %v", err)
		}

		failures := fake.failed()
		if len(failures) != 1 {
			t.Fatalf("Save recorded %d failures, want 1: %q", len(failures), failures)
		}

		for _, want := range []string{
			"applied and not saved",
			"replayed: &{id:a-1 owner: balance:10}",
			"loaded:   &{id:a-1 owner:ada balance:10}",
		} {
			if !strings.Contains(failures[0], want) {
				t.Errorf("the failure of Save does not hold %q:\n%s", want, failures[0])
			}
		}
	})

	t.Run("ES-18 a fact applied and never saved fails the test when it ends", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)

		handle(t, repository, func(a *account) accountEvent { return a.open("ada") })

		aggregate, _, err := repository.Load(t.Context(), "a-1")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}

		aggregate.deposit(10)

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Fatalf("failures before the end of the test (-want +got):\n%s", diff)
		}

		fake.end()

		failures := fake.failed()
		if len(failures) != 1 {
			t.Fatalf("the end of the test recorded %d failures, want 1: %q", len(failures), failures)
		}

		for _, want := range []string{
			"applied and not saved",
			"replayed: &{id:a-1 owner:ada balance:0}",
			"loaded:   &{id:a-1 owner:ada balance:10}",
		} {
			if !strings.Contains(failures[0], want) {
				t.Errorf("the failure at the end does not hold %q:\n%s", want, failures[0])
			}
		}
	})

	t.Run("ES-18 a fact applied and never saved fails beside a fact whose Save conflicted at one revision", func(t *testing.T) {
		fake, repository := newRecordedRepository(t)
		ctx := t.Context()

		handle(t, repository, func(a *account) accountEvent { return a.open("ada") })

		winner, winnerRevision, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("Load of the handler that saves: %v", err)
		}

		refused, refusedRevision, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("Load of the handler whose Save conflicts: %v", err)
		}

		forgotten, _, err := repository.Load(ctx, "a-1")
		if err != nil {
			t.Fatalf("Load of the handler that never saves: %v", err)
		}

		if _, err := repository.Save(ctx, winnerRevision, winner.deposit(5)); err != nil {
			t.Fatalf("Save of the handler that saves: %v", err)
		}

		if _, err := repository.Save(ctx, refusedRevision, refused.deposit(10)); !errors.Is(err, es.ErrConflict) {
			t.Fatalf("Save returned %v, want an error matching es.ErrConflict", err)
		}

		forgotten.deposit(20)
		fake.end()

		failures := fake.failed()
		if len(failures) != 1 {
			t.Fatalf("the end of the test recorded %d failures, want 1: %q", len(failures), failures)
		}

		for _, want := range []string{
			"applied and not saved",
			"replayed: &{id:a-1 owner:ada balance:0}",
			"loaded:   &{id:a-1 owner:ada balance:20}",
		} {
			if !strings.Contains(failures[0], want) {
				t.Errorf("the failure at the end does not hold %q:\n%s", want, failures[0])
			}
		}
	})

	t.Run("a create that returns nil while Load replays makes Load return ErrIncompleteRepository", func(t *testing.T) {
		fake := &recorder{}
		calls := 0
		create := func(id string) *account {
			calls++
			if calls == 2 {
				return nil
			}

			return newAccount(id)
		}

		repository := estest.NewRepository[*account, accountEvent](fake, "account", create)

		aggregate, _, err := repository.Load(t.Context(), "a-1")
		if !errors.Is(err, es.ErrIncompleteRepository) {
			t.Errorf("Load returned %v, want an error matching es.ErrIncompleteRepository", err)
		}

		if aggregate != nil {
			t.Errorf("Load returned %+v, want a nil aggregate", aggregate)
		}

		fake.end()

		if diff := cmp.Diff([]string(nil), fake.failed()); diff != "" {
			t.Errorf("failures (-want +got):\n%s", diff)
		}
	})

	t.Run("an empty name or a nil create calls Fatal", func(t *testing.T) {
		for _, tc := range []struct {
			subtest string
			name    string
			create  func(id string) *account
		}{
			{subtest: "empty name", name: "", create: newAccount},
			{subtest: "nil create", name: "account", create: nil},
		} {
			t.Run(tc.subtest, func(t *testing.T) {
				fake := &recorder{}

				if repository := estest.NewRepository[*account, accountEvent](fake, tc.name, tc.create); repository != nil {
					t.Errorf("NewRepository returned %v, want nil", repository)
				}

				want := []string{"estest: NewRepository needs an aggregate name and a create function"}
				if diff := cmp.Diff(want, fake.failed()); diff != "" {
					t.Errorf("failures (-want +got):\n%s", diff)
				}
			})
		}
	})
}
