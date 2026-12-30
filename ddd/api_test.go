package ddd_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// removedAPI is what the amendment that keeps the product's domain free of
// the foundation took out of ddd, and what must not come back.
var removedAPI = []string{
	"Aggregate",
	"NewAggregate",
	"Record",
	"UncommittedEvents",
	"CommitEvents",
	"EventApplier",
	"StateChanges",
	"StateChange",
	"Apply",
	"NewStateChanges",
	"ErrNilApplier",
	"ErrUnappliedEvent",
	"ErrAmbiguousStateChange",
	"ErrNilStateChange",
	"IDer",
	"Equals",
}

// declaredAPI returns every exported name that the non-test Go files of
// the package in the current directory declare at the top level, and every
// exported method name, each once.
func declaredAPI(t *testing.T) []string {
	t.Helper()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("listing the Go files: %v", err)
	}

	var names []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s: %v", file, err)
		}
		for _, declaration := range parsed.Decls {
			names = append(names, exportedNamesOf(declaration)...)
		}
	}
	slices.Sort(names)

	return slices.Compact(names)
}

// exportedNamesOf returns the exported names declaration declares: a
// function or a method, or the types, constants and variables of a general
// declaration.
func exportedNamesOf(declaration ast.Decl) []string {
	var names []string

	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		names = append(names, declared.Name.Name)
	case *ast.GenDecl:
		for _, spec := range declared.Specs {
			names = append(names, specNames(spec)...)
		}
	}

	return slices.DeleteFunc(names, func(name string) bool { return !token.IsExported(name) })
}

// specNames returns the names a type, constant or variable spec declares.
func specNames(spec ast.Spec) []string {
	switch declared := spec.(type) {
	case *ast.TypeSpec:
		return []string{declared.Name.Name}
	case *ast.ValueSpec:
		names := make([]string, 0, len(declared.Names))
		for _, name := range declared.Names {
			names = append(names, name.Name)
		}

		return names
	default:
		return nil
	}
}

func TestRemovedAPI(t *testing.T) {
	t.Run("DDD-89 the exported API of ddd declares none of the removed names", func(t *testing.T) {
		declared := declaredAPI(t)

		for _, present := range []string{"NewAggregateEvent", "Entity", "ErrNilPayload", "Publish"} {
			if !slices.Contains(declared, present) {
				t.Fatalf("the names read from the package lack %s, which it declares: the reading of the package is broken", present)
			}
		}

		for _, name := range removedAPI {
			if slices.Contains(declared, name) {
				t.Errorf("ddd declares %s, which the amendment removed", name)
			}
		}
	})
}
