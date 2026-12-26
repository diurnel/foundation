package marshaling_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/marshaling"
)

func TestUnknownName(t *testing.T) {
	const unknown = "ordering.Unknown"

	t.Run("MARSH-07 marshaling under a name never registered returns no bytes and ErrUnregistered with the name", func(t *testing.T) {
		reg, _ := registered(t)

		data, err := reg.Marshal(unknown, &orderPlaced{OrderID: "42"})
		if !errors.Is(err, marshaling.ErrUnregistered) {
			t.Fatalf("got %v, want ErrUnregistered", err)
		}
		if data != nil {
			t.Errorf("returned bytes %q with the error", data)
		}
		if !strings.Contains(err.Error(), unknown) {
			t.Errorf("error %q does not contain the name %q", err, unknown)
		}
	})

	t.Run("MARSH-08 unmarshaling under a name never registered returns no value and ErrUnregistered with the name", func(t *testing.T) {
		reg, _ := registered(t)

		v, err := reg.Unmarshal(unknown, []byte(`{"order_id":"42"}`))
		if !errors.Is(err, marshaling.ErrUnregistered) {
			t.Fatalf("got %v, want ErrUnregistered", err)
		}
		if v != nil {
			t.Errorf("returned %v with the error", v)
		}
		if !strings.Contains(err.Error(), unknown) {
			t.Errorf("error %q does not contain the name %q", err, unknown)
		}
	})
}

func TestValueType(t *testing.T) {
	t.Run("MARSH-09 a T and a non-nil *T are both marshaled under a name registered for T with JSON", func(t *testing.T) {
		reg, _ := registered(t)
		value := placedOrder()
		want, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		byValue, err := reg.Marshal(orderPlacedName, value)
		if err != nil {
			t.Fatalf("Marshal of a T: %v", err)
		}
		if diff := cmp.Diff(string(want), string(byValue)); diff != "" {
			t.Errorf("bytes of a T (-want +got):\n%s", diff)
		}

		byPointer, err := reg.Marshal(orderPlacedName, &value)
		if err != nil {
			t.Fatalf("Marshal of a *T: %v", err)
		}
		if diff := cmp.Diff(string(want), string(byPointer)); diff != "" {
			t.Errorf("bytes of a *T (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-10 a value of another type returns no bytes and ErrTypeMismatch naming both types", func(t *testing.T) {
		reg, _ := registered(t)

		for title, v := range map[string]any{
			"a pointer to another type": &orderCancelled{OrderID: "42", Reason: "late"},
			"a value of another type":   orderCancelled{OrderID: "42"},
			"a pointer to a pointer":    new(*orderPlaced),
			"a string":                  "ordering.OrderPlaced",
		} {
			data, err := reg.Marshal(orderPlacedName, v)
			if !errors.Is(err, marshaling.ErrTypeMismatch) {
				t.Errorf("%s: got %v, want ErrTypeMismatch", title, err)
				continue
			}
			if data != nil {
				t.Errorf("%s: returned bytes %q with the error", title, data)
			}
			registeredType, received := "marshaling_test.orderPlaced", fmt.Sprintf("%T", v)
			if !strings.Contains(err.Error(), registeredType) || !strings.Contains(err.Error(), received) {
				t.Errorf("%s: error %q does not name both %s and %s", title, err, registeredType, received)
			}
		}
	})

	t.Run("MARSH-10 an untyped nil returns no bytes and ErrTypeMismatch", func(t *testing.T) {
		reg, _ := registered(t)

		data, err := reg.Marshal(orderPlacedName, nil)
		if !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Fatalf("got %v, want ErrTypeMismatch", err)
		}
		if data != nil {
			t.Errorf("returned bytes %q with the error", data)
		}
		if !strings.Contains(err.Error(), "marshaling_test.orderPlaced") {
			t.Errorf("error %q does not name the registered type", err)
		}
	})

	t.Run("MARSH-26 a nil *T returns no bytes and ErrTypeMismatch, by name and through the identifier", func(t *testing.T) {
		reg, typ := registered(t)
		var none *orderPlaced

		data, err := reg.Marshal(orderPlacedName, none)
		if !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("by name: got %v, want ErrTypeMismatch", err)
		}
		if data != nil {
			t.Errorf("by name: returned bytes %q", data)
		}

		data, err = typ.Marshal(nil)
		if !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("through the identifier: got %v, want ErrTypeMismatch", err)
		}
		if data != nil {
			t.Errorf("through the identifier: returned bytes %q", data)
		}
	})
}

func TestInvalidBytes(t *testing.T) {
	t.Run("MARSH-11 bytes that are not JSON return no value and an error that reaches the decoder's syntax error", func(t *testing.T) {
		reg, typ := registered(t)

		v, err := reg.Unmarshal(orderPlacedName, []byte(`{not json`))
		var syntax *json.SyntaxError
		if !errors.As(err, &syntax) {
			t.Fatalf("by name: got %v, want an error wrapping *json.SyntaxError", err)
		}
		if v != nil {
			t.Errorf("by name: returned %v with the error", v)
		}

		got, err := typ.Unmarshal([]byte(`{not json`))
		if !errors.As(err, &syntax) {
			t.Errorf("through the identifier: got %v, want an error wrapping *json.SyntaxError", err)
		}
		if got != nil {
			t.Errorf("through the identifier: returned %v with the error", got)
		}
	})

	t.Run("MARSH-11 JSON of the wrong shape returns no value and an error that reaches the decoder's type error", func(t *testing.T) {
		reg, _ := registered(t)

		v, err := reg.Unmarshal(orderPlacedName, []byte(`{"order_id":7}`))
		var wrongType *json.UnmarshalTypeError
		if !errors.As(err, &wrongType) {
			t.Fatalf("got %v, want an error wrapping *json.UnmarshalTypeError", err)
		}
		if v != nil {
			t.Errorf("returned %v with the error", v)
		}
	})
}

func TestUnmarshalAs(t *testing.T) {
	t.Run("MARSH-12 asking for the pointer to the registered type returns it with no assertion", func(t *testing.T) {
		reg, _ := registered(t)

		var got *orderPlaced
		got, err := marshaling.UnmarshalAs[*orderPlaced](reg, orderPlacedName, []byte(`{"order_id":"42","total":10}`))
		if err != nil {
			t.Fatalf("UnmarshalAs: %v", err)
		}
		if diff := cmp.Diff(&orderPlaced{OrderID: "42", Total: 10}, got); diff != "" {
			t.Errorf("value (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-12 asking for an interface the pointer implements returns the decoded value as it", func(t *testing.T) {
		reg := marshaling.New()
		if _, err := marshaling.RegisterKeyed[shipmentDelivered](reg, marshaling.NewJSON()); err != nil {
			t.Fatalf("RegisterKeyed: %v", err)
		}

		var got marshaling.Keyed
		got, err := marshaling.UnmarshalAs[marshaling.Keyed](reg, "shipping.ShipmentDelivered", []byte(`{"shipment_id":"S-2"}`))
		if err != nil {
			t.Fatalf("UnmarshalAs: %v", err)
		}
		if diff := cmp.Diff(marshaling.Keyed(&shipmentDelivered{ShipmentID: "S-2"}), got); diff != "" {
			t.Errorf("value (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-13 asking for a type the pointer neither is nor implements returns ErrTypeMismatch", func(t *testing.T) {
		reg, _ := registered(t)
		data := []byte(`{"order_id":"42"}`)

		if got, err := marshaling.UnmarshalAs[*orderCancelled](reg, orderPlacedName, data); !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("another pointer type: got %v, want ErrTypeMismatch", err)
		} else if got != nil {
			t.Errorf("another pointer type: returned %v with the error", got)
		}

		if got, err := marshaling.UnmarshalAs[fmt.Stringer](reg, orderPlacedName, data); !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("an interface it does not implement: got %v, want ErrTypeMismatch", err)
		} else if got != nil {
			t.Errorf("an interface it does not implement: returned %v with the error", got)
		}

		if got, err := marshaling.UnmarshalAs[orderPlaced](reg, orderPlacedName, data); !errors.Is(err, marshaling.ErrTypeMismatch) {
			t.Errorf("the registered type by value: got %v, want ErrTypeMismatch", err)
		} else if diff := cmp.Diff(orderPlaced{}, got); diff != "" {
			t.Errorf("the registered type by value: returned a non-zero value with the error:\n%s", diff)
		}
	})
}

func TestNilRegistry(t *testing.T) {
	t.Run("MARSH-28 marshaling and unmarshaling on a nil registry return ErrUnregistered", func(t *testing.T) {
		var reg *marshaling.Registry

		data, err := reg.Marshal(orderPlacedName, &orderPlaced{OrderID: "42"})
		if !errors.Is(err, marshaling.ErrUnregistered) {
			t.Errorf("Marshal: got %v, want ErrUnregistered", err)
		}
		if data != nil {
			t.Errorf("Marshal returned bytes %q", data)
		}

		v, err := reg.Unmarshal(orderPlacedName, []byte(`{"order_id":"42"}`))
		if !errors.Is(err, marshaling.ErrUnregistered) {
			t.Errorf("Unmarshal: got %v, want ErrUnregistered", err)
		}
		if v != nil {
			t.Errorf("Unmarshal returned %v", v)
		}

		got, err := marshaling.UnmarshalAs[*orderPlaced](reg, orderPlacedName, []byte(`{"order_id":"42"}`))
		if !errors.Is(err, marshaling.ErrUnregistered) {
			t.Errorf("UnmarshalAs: got %v, want ErrUnregistered", err)
		}
		if got != nil {
			t.Errorf("UnmarshalAs returned %v", got)
		}
	})
}
