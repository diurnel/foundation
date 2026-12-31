package es_test

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/marshaling"
)

// The compiler proves that *marshaling.Registry satisfies Codec.
var _ es.Codec = (*marshaling.Registry)(nil)

// docOf returns the doc comment of the type name declared in the non-test
// files of the package es, and of each of its interface methods.
func docOf(t *testing.T, name string) string {
	t.Helper()

	fset := token.NewFileSet()
	files := make([]*ast.File, 0, 2)
	for _, file := range []string{"eventstore.go", "codec.go"} {
		parsed, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parsing %s: %v", file, err)
		}
		files = append(files, parsed)
	}

	documented, err := doc.NewFromFiles(fset, files, "github.com/diurnel/foundation/es")
	if err != nil {
		t.Fatalf("reading the documentation of es: %v", err)
	}

	for _, typ := range documented.Types {
		if typ.Name != name {
			continue
		}

		var text strings.Builder
		text.WriteString(typ.Doc)
		ast.Inspect(typ.Decl, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && field.Doc != nil {
				text.WriteString(field.Doc.Text())
			}

			return true
		})

		return text.String()
	}

	t.Fatalf("es declares no type %s in eventstore.go or codec.go", name)

	return ""
}

func TestPorts(t *testing.T) {
	t.Run("ES-21 EventStore and Codec are interfaces declared in es", func(t *testing.T) {
		for _, typ := range []reflect.Type{reflect.TypeFor[es.EventStore](), reflect.TypeFor[es.Codec]()} {
			if typ.Kind() != reflect.Interface {
				t.Errorf("es.%s is a %s, want an interface", typ.Name(), typ.Kind())
			}
			if typ.PkgPath() != "github.com/diurnel/foundation/es" {
				t.Errorf("%s is declared in %s, want es", typ.Name(), typ.PkgPath())
			}
		}
	})

	t.Run("ES-21 the doc comment of EventStore says the append checks the version and writes atomically and returns ErrConflict", func(t *testing.T) {
		text := strings.Join(strings.Fields(docOf(t, "EventStore")), " ")

		for _, want := range []string{"checks the version and writes the event in one atomic operation", "ErrConflict", "is not at version expected"} {
			if !strings.Contains(text, want) {
				t.Errorf("the doc comment of EventStore does not say %q:\n%s", want, text)
			}
		}
	})

	t.Run("ES-21 *marshaling.Registry satisfies Codec", func(t *testing.T) {
		var codec es.Codec = marshaling.New()

		if _, ok := codec.(*marshaling.Registry); !ok {
			t.Errorf("a *marshaling.Registry held as an es.Codec is a %T", codec)
		}
	})
}
