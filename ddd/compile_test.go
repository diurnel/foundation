package ddd_test

import (
	"os/exec"
	"strings"
	"testing"
)

// build compiles the package in the directory dir, given relative to the
// directory of this test, and returns what the compiler printed.
func build(t *testing.T, dir string) (string, error) {
	t.Helper()

	output, err := exec.CommandContext(t.Context(), "go", "build", dir).CombinedOutput()

	return string(output), err
}

// mustBuild fails the test when the package in dir does not build.
func mustBuild(t *testing.T, dir string) {
	t.Helper()

	output, err := build(t, dir)
	if err != nil {
		t.Fatalf("go build %s: %v\n%s", dir, err, output)
	}
}

// mustNotBuild fails the test unless the package in dir fails to build
// with exactly one error in file, whose message holds every text of wants.
// An unrelated build error therefore does not pass the test.
func mustNotBuild(t *testing.T, dir, file string, wants ...string) {
	t.Helper()

	output, err := build(t, dir)
	if err == nil {
		t.Fatalf("go build %s succeeded, want a compile error\n%s", dir, output)
	}

	for _, want := range append([]string{file}, wants...) {
		if !strings.Contains(output, want) {
			t.Errorf("compiler output does not contain %q:\n%s", want, output)
		}
	}
	if lines := strings.Count(output, file+":"); lines != 1 {
		t.Errorf("compiler reported %d errors in %s, want 1:\n%s", lines, file, output)
	}
}

func TestCompile(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is required to prove what does and what does not compile: %v", err)
	}

	t.Run("DDD-27 a handler of the dispatcher's payload type compiles", func(t *testing.T) {
		mustBuild(t, "./testdata/match")
	})

	t.Run("DDD-27 a handler of another payload type fails to compile at Subscribe", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/mismatch",
			"mismatch.go",
			"cannot use handler",
			"ddd.EventHandlerFunc[int]",
			"ddd.EventHandler[string]",
			"in argument to dispatcher.Subscribe",
		)
	})

	t.Run("DDD-49 a payload of the aggregate's event type compiles as an argument of Record", func(t *testing.T) {
		mustBuild(t, "./testdata/record")
	})

	t.Run("DDD-49 a payload that does not implement the aggregate's event type fails to compile at Record", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/recordmismatch",
			"recordmismatch.go",
			"cannot use InvoicePaid{",
			"as OrderEvent value in argument to o.Record",
			"InvoicePaid does not implement OrderEvent",
			"missing method orderEvent",
		)
	})

	t.Run("DDD-72 a value with no ApplyEvent method fails to compile as the EventApplier of Record", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/recordunapplied",
			"recordunapplied.go",
			"cannot use o (variable of type *order)",
			"as ddd.EventApplier[OrderEvent] value in argument to o.Record",
			"*order does not implement ddd.EventApplier[OrderEvent]",
			"missing method ApplyEvent",
		)
	})

	t.Run("DDD-50 the payload of an uncommitted event compiles as the aggregate's event type with no type assertion", func(t *testing.T) {
		mustBuild(t, "./testdata/payload")
	})

	t.Run("DDD-56 On compiles with a dispatcher and a handler function and no explicit type argument", func(t *testing.T) {
		mustBuild(t, "./testdata/on")
	})

	t.Run("DDD-60 a payload with an EventName method compiles as an argument of NewEvent", func(t *testing.T) {
		mustBuild(t, "./testdata/named")
	})

	t.Run("DDD-60 a payload with no EventName method fails to compile at NewEvent", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/unnamed",
			"unnamed.go",
			"in call to ddd.NewEvent",
			"OrderPlaced",
			"does not satisfy ddd.EventNamer",
			"missing method EventName",
		)
	})

	t.Run("DDD-68 Apply compiles with a method expression of the aggregate and no explicit type argument", func(t *testing.T) {
		mustBuild(t, "./testdata/apply")
	})

	t.Run("DDD-68 Apply fails to compile with a method whose payload type has no EventName method", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/applyunnamed",
			"applyunnamed.go",
			"in call to ddd.Apply",
			"InvoiceIssued",
			"does not satisfy ddd.EventNamer",
			"missing method EventName",
		)
	})

	t.Run("DDD-75 Apply of a table declared with NewStateChanges[E] fails to compile with an event of another event type", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/applyforeign",
			"applyforeign.go",
			"cannot use event (variable of interface type ddd.Event[OrderEvent])",
			"as ddd.Event[InvoiceEvent] value in argument to invoiceStateChanges.Apply",
		)
	})
}
