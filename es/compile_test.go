package es_test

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

	t.Run("ES-07 a Revision of the repository's own fact type compiles as an argument of Save", func(t *testing.T) {
		mustBuild(t, "./testdata/samerevision")
	})

	t.Run("ES-07 a Revision of another fact type fails to compile as an argument of Save", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/foreignrevision",
			"foreignrevision.go",
			"cannot use revision",
			"es.Revision[InvoiceEvent]",
			"es.Revision[OrderEvent]",
			"in argument to orders.Save",
		)
	})

	t.Run("ES-48 a pointer aggregate type compiles as the A of NewAggregateRepository", func(t *testing.T) {
		mustBuild(t, "./testdata/pointeraggregate")
	})

	t.Run("ES-48 an aggregate type that is not a pointer fails to compile as the A of NewAggregateRepository", func(t *testing.T) {
		mustNotBuild(
			t,
			"./testdata/valueaggregate",
			"valueaggregate.go",
			"in call to es.NewAggregateRepository",
			"A (type Order) does not satisfy",
			"*T",
		)
	})
}
