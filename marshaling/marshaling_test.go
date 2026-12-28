package marshaling_test

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/marshaling"
)

type item struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

type orderPlaced struct {
	OrderID string   `json:"order_id"`
	Items   []item   `json:"items"`
	Total   float64  `json:"total"`
	Notes   *string  `json:"notes,omitempty"`
	Tags    []string `json:"tags"`
}

type orderCancelled struct {
	OrderID string `json:"order_id"`
	Reason  string `json:"reason"`
}

const (
	orderPlacedName    = "ordering.OrderPlaced"
	orderCancelledName = "ordering.OrderCancelled"
)

func placedOrder() orderPlaced {
	return orderPlaced{
		OrderID: "42",
		Items:   []item{{SKU: "A-1", Quantity: 2}, {SKU: "B-7", Quantity: 1}},
		Total:   129.9,
	}
}

// registered returns a registry holding orderPlaced under orderPlacedName,
// with its identifier.
func registered(t *testing.T) (*marshaling.Registry, marshaling.Type[orderPlaced]) {
	t.Helper()

	reg := marshaling.New()
	typ, err := marshaling.Register[orderPlaced](reg, orderPlacedName, marshaling.NewJSON())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	return reg, typ
}

func TestJSON(t *testing.T) {
	t.Run("MARSH-01 marshals to the bytes json.Marshal returns", func(t *testing.T) {
		reg, _ := registered(t)
		value := placedOrder()
		want, err := json.Marshal(&value)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		got, err := reg.Marshal(orderPlacedName, &value)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if diff := cmp.Diff(string(want), string(got)); diff != "" {
			t.Errorf("bytes differ from encoding/json (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-02 unmarshals bytes of json.Marshal into a new pointer equal to the original", func(t *testing.T) {
		reg, _ := registered(t)
		want := placedOrder()
		data, err := json.Marshal(&want)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		first, err := reg.Unmarshal(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if diff := cmp.Diff(&want, first); diff != "" {
			t.Errorf("value differs from the original (-want +got):\n%s", diff)
		}

		second, err := reg.Unmarshal(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Unmarshal, second call: %v", err)
		}
		if first.(*orderPlaced) == second.(*orderPlaced) {
			t.Errorf("two calls returned the same pointer; each must return a new value")
		}
	})
}

func TestRegister(t *testing.T) {
	t.Run("MARSH-03 a non-pointer type registered under an explicit name is marshaled and unmarshaled under it", func(t *testing.T) {
		reg := marshaling.New()
		if _, err := marshaling.Register[orderCancelled](reg, orderCancelledName, marshaling.NewJSON()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		want := orderCancelled{OrderID: "42", Reason: "changed my mind"}

		data, err := reg.Marshal(orderCancelledName, &want)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if diff := cmp.Diff(`{"order_id":"42","reason":"changed my mind"}`, string(data)); diff != "" {
			t.Errorf("bytes (-want +got):\n%s", diff)
		}

		got, err := reg.Unmarshal(orderCancelledName, data)
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if diff := cmp.Diff(&want, got); diff != "" {
			t.Errorf("value (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-17 the constructor returns a type that another package can name", func(t *testing.T) {
		reg := marshaling.New()
		hasType[*marshaling.Registry](&reg)

		if _, err := marshaling.Register[orderPlaced](reg, orderPlacedName, marshaling.NewJSON()); err != nil {
			t.Fatalf("Register on the constructed registry: %v", err)
		}
		if _, err := reg.Marshal(orderPlacedName, &orderPlaced{OrderID: "42"}); err != nil {
			t.Errorf("Marshal on the constructed registry: %v", err)
		}
	})
}

// hasType compiles only when the variable it is given a pointer to has
// exactly the type T: a pointer to any other type, even one assignable to T,
// is not a *T. It asserts a public signature at compile time and does nothing
// at run time.
func hasType[T any](*T) {}

func TestType(t *testing.T) {
	t.Run("MARSH-22 a successful registration returns an identifier whose Name is the registered name", func(t *testing.T) {
		_, typ := registered(t)

		if diff := cmp.Diff(orderPlacedName, typ.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-23 the identifier marshals a *T to the same bytes as its name does", func(t *testing.T) {
		reg, typ := registered(t)
		value := placedOrder()
		want, err := reg.Marshal(orderPlacedName, &value)
		if err != nil {
			t.Fatalf("Marshal by name: %v", err)
		}

		got, err := typ.Marshal(&value)
		if err != nil {
			t.Fatalf("Marshal through the identifier: %v", err)
		}
		if len(got) == 0 {
			t.Fatalf("the identifier returned no bytes")
		}
		if diff := cmp.Diff(string(want), string(got)); diff != "" {
			t.Errorf("bytes differ from the by-name result (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-24 the identifier unmarshals to a *T equal to what its name returns", func(t *testing.T) {
		reg, typ := registered(t)
		original := placedOrder()
		data, err := json.Marshal(&original)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		want, err := reg.Unmarshal(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Unmarshal by name: %v", err)
		}

		var got *orderPlaced
		got, err = typ.Unmarshal(data)
		if err != nil {
			t.Fatalf("Unmarshal through the identifier: %v", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("value differs from the by-name result (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(&original, got); diff != "" {
			t.Errorf("value differs from the original (-want +got):\n%s", diff)
		}
	})
}
