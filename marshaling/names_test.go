package marshaling_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// exportedIdentifiers parses the non-test files of the package directory and
// returns every exported identifier they declare: types, functions, methods,
// variables, constants, struct fields and interface methods.
func exportedIdentifiers(t *testing.T) []string {
	t.Helper()

	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading the package directory: %v", err)
	}

	var names []string
	add := func(idents ...*ast.Ident) {
		for _, ident := range idents {
			if ident.IsExported() {
				names = append(names, ident.Name)
			}
		}
	}
	addFields := func(node ast.Node) {
		ast.Inspect(node, func(n ast.Node) bool {
			var fields *ast.FieldList
			switch typ := n.(type) {
			case *ast.StructType:
				fields = typ.Fields
			case *ast.InterfaceType:
				fields = typ.Methods
			}
			if fields != nil {
				for _, field := range fields.List {
					add(field.Names...)
				}
			}

			return true
		})
	}

	fset := token.NewFileSet()
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		parsed, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s: %v", name, err)
		}

		for _, decl := range parsed.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				add(decl.Name)
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(spec.Name)
						addFields(spec.Type)
					case *ast.ValueSpec:
						add(spec.Names...)
						if spec.Type != nil {
							addFields(spec.Type)
						}
					}
				}
			}
		}
	}

	return names
}

func TestExportedNames(t *testing.T) {
	t.Run("MARSH-19 no exported identifier contains Serde, Serializ or Deserializ in any letter case", func(t *testing.T) {
		names := exportedIdentifiers(t)
		if len(names) == 0 {
			t.Fatalf("found no exported identifier: the walk of the package is broken")
		}

		for _, name := range names {
			lower := strings.ToLower(name)
			for _, banned := range []string{"serde", "serializ", "deserializ"} {
				if strings.Contains(lower, banned) {
					t.Errorf("exported identifier %s contains %q", name, banned)
				}
			}
		}
	})

	t.Run("MARSH-20 no exported identifier starts with Must", func(t *testing.T) {
		names := exportedIdentifiers(t)
		if len(names) == 0 {
			t.Fatalf("found no exported identifier: the walk of the package is broken")
		}

		for _, name := range names {
			if strings.HasPrefix(name, "Must") {
				t.Errorf("exported identifier %s starts with Must", name)
			}
		}
	})
}
