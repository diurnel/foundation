package ddd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/ddd"
)

// customer is something with an identity that is not an Entity.
type customer struct {
	id string
}

// ID returns the identity of the customer. It reads a field, so it panics
// on a nil *customer.
func (c *customer) ID() string { return c.id }

// hasType compiles only when the variable it is given a pointer to has
// exactly the type T: a pointer to any other type, even one assignable to T,
// is not a *T. It asserts a public signature at compile time and does nothing
// at run time.
func hasType[T any](*T) {}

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

	t.Run("DDD-02 two entities with the same ID are equal, whatever their names", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")

		for title, other := range map[string]ddd.Entity{
			"same ID and same name":  ddd.NewEntity("order-42", "ordering.Order"),
			"same ID and other name": ddd.NewEntity("order-42", "billing.Invoice"),
		} {
			if !entity.Equals(other) {
				t.Errorf("%s: Equals = false, want true", title)
			}
			if !other.Equals(entity) {
				t.Errorf("%s, reversed: Equals = false, want true", title)
			}
		}
	})

	t.Run("DDD-03 two entities with different IDs are not equal, even with the same name", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")

		for title, other := range map[string]ddd.Entity{
			"other ID and same name":  ddd.NewEntity("order-43", "ordering.Order"),
			"other ID and other name": ddd.NewEntity("order-43", "billing.Invoice"),
			"the zero entity":         {},
		} {
			if entity.Equals(other) {
				t.Errorf("%s: Equals = true, want false", title)
			}
			if other.Equals(entity) {
				t.Errorf("%s, reversed: Equals = true, want false", title)
			}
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

	t.Run("Equals returns false for a nil IDer", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")

		if entity.Equals(nil) {
			t.Error("Equals(nil) = true, want false")
		}
		if (ddd.Entity{}).Equals(nil) {
			t.Error("Equals(nil) on the zero entity = true, want false")
		}
	})

	t.Run("Equals returns false for a nil pointer held as an IDer, without panicking", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")

		var noCustomer *customer
		if entity.Equals(noCustomer) {
			t.Error("Equals(nil *customer) = true, want false")
		}

		var noAggregate *ddd.Aggregate[orderEvent]
		if entity.Equals(noAggregate) {
			t.Error("Equals(nil *Aggregate) = true, want false")
		}
		if (ddd.Entity{}).Equals(noCustomer) {
			t.Error("Equals(nil *customer) on the zero entity = true, want false")
		}
	})

	t.Run("Equals compares with anything that has an ID", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")

		if !entity.Equals(&customer{id: "order-42"}) {
			t.Error("Equals with the same ID = false, want true")
		}
		if entity.Equals(&customer{id: "order-43"}) {
			t.Error("Equals with another ID = true, want false")
		}
	})

	t.Run("an entity equals an aggregate with the same ID", func(t *testing.T) {
		entity := ddd.NewEntity("order-42", "ordering.Order")
		same := ddd.NewAggregate[orderEvent]("order-42", "ordering.Order")
		other := ddd.NewAggregate[orderEvent]("order-43", "ordering.Order")

		if !entity.Equals(&same) {
			t.Error("entity.Equals(aggregate with the same ID) = false, want true")
		}
		if !same.Equals(entity) {
			t.Error("aggregate.Equals(entity with the same ID) = false, want true")
		}
		if entity.Equals(&other) {
			t.Error("entity.Equals(aggregate with another ID) = true, want false")
		}
		if other.Equals(entity) {
			t.Error("aggregate.Equals(entity with another ID) = true, want false")
		}
	})
}
