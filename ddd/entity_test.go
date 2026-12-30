package ddd_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// hasType compiles only when the variable it is given a pointer to has
// exactly the type T: a pointer to any other type, even one assignable to T,
// is not a *T. It asserts a public signature at compile time and does nothing
// at run time.
func hasType[T any](*T) {}

// exportedMethods returns the sorted names of the exported methods of typ.
func exportedMethods(typ reflect.Type) []string {
	names := make([]string, 0, typ.NumMethod())
	for method := range typ.Methods() {
		names = append(names, method.Name)
	}
	slices.Sort(names)

	return names
}

// exportedFields returns the names of the exported fields of the struct
// typ, embedded ones included.
func exportedFields(typ reflect.Type) []string {
	var names []string
	for field := range typ.Fields() {
		if field.IsExported() {
			names = append(names, field.Name)
		}
	}

	return names
}

func TestEntity(t *testing.T) {
	t.Run("DDD-01 returns an Entity whose ID and Name are the two values it was created with", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")
		hasType[ddd.Entity](&entity)

		if diff := cmp.Diff("order-42", entity.ID()); diff != "" {
			t.Errorf("ID (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("ordering.Order", entity.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}
	})

	t.Run("the zero entity has an empty ID and an empty name", func(t *testing.T) {
		var entity ddd.Entity

		if diff := cmp.Diff("", entity.ID()); diff != "" {
			t.Errorf("ID (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff("", entity.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}
	})

	t.Run("DDD-12 Entity offers only ID and Name, and no exported field", func(t *testing.T) {
		entity := reflect.TypeFor[ddd.Entity]()

		if diff := cmp.Diff([]string{"ID", "Name"}, exportedMethods(entity)); diff != "" {
			t.Errorf("exported methods of Entity (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"ID", "Name"}, exportedMethods(reflect.PointerTo(entity))); diff != "" {
			t.Errorf("exported methods of *Entity (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string(nil), exportedFields(entity)); diff != "" {
			t.Errorf("exported fields of Entity (-want +got):\n%s", diff)
		}
	})
}
