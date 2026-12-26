package marshaling_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/marshaling"
)

type shipmentDispatched struct {
	ShipmentID string `json:"shipment_id"`
}

func (shipmentDispatched) Key() string { return "shipping.ShipmentDispatched" }

type shipmentDelivered struct {
	ShipmentID string `json:"shipment_id"`
}

func (*shipmentDelivered) Key() string { return "shipping.ShipmentDelivered" }

// assertUnregistered fails unless name yields ErrUnregistered on both paths.
func assertUnregistered(t *testing.T, reg *marshaling.Registry, name string, v any) {
	t.Helper()

	if _, err := reg.Marshal(name, v); !errors.Is(err, marshaling.ErrUnregistered) {
		t.Errorf("Marshal(%q): got %v, want ErrUnregistered: something was registered", name, err)
	}
	if _, err := reg.Unmarshal(name, []byte(`{}`)); !errors.Is(err, marshaling.ErrUnregistered) {
		t.Errorf("Unmarshal(%q): got %v, want ErrUnregistered: something was registered", name, err)
	}
}

func TestRegisterKeyed(t *testing.T) {
	t.Run("MARSH-04 a type whose Key has a value receiver is registered under the string it returns", func(t *testing.T) {
		reg := marshaling.New()
		typ, err := marshaling.RegisterKeyed[shipmentDispatched](reg, marshaling.NewJSON())
		if err != nil {
			t.Fatalf("RegisterKeyed: %v", err)
		}
		if diff := cmp.Diff("shipping.ShipmentDispatched", typ.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}

		got, err := reg.Unmarshal("shipping.ShipmentDispatched", []byte(`{"shipment_id":"S-1"}`))
		if err != nil {
			t.Fatalf("Unmarshal under the name Key returns: %v", err)
		}
		if diff := cmp.Diff(&shipmentDispatched{ShipmentID: "S-1"}, got); diff != "" {
			t.Errorf("value (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-04 a type whose Key has a pointer receiver is registered under the string it returns", func(t *testing.T) {
		reg := marshaling.New()
		typ, err := marshaling.RegisterKeyed[shipmentDelivered](reg, marshaling.NewJSON())
		if err != nil {
			t.Fatalf("RegisterKeyed: %v", err)
		}
		if diff := cmp.Diff("shipping.ShipmentDelivered", typ.Name()); diff != "" {
			t.Errorf("Name (-want +got):\n%s", diff)
		}

		got, err := reg.Unmarshal("shipping.ShipmentDelivered", []byte(`{"shipment_id":"S-2"}`))
		if err != nil {
			t.Fatalf("Unmarshal under the name Key returns: %v", err)
		}
		if diff := cmp.Diff(&shipmentDelivered{ShipmentID: "S-2"}, got); diff != "" {
			t.Errorf("value (-want +got):\n%s", diff)
		}
	})
}

func TestRegisterTwice(t *testing.T) {
	t.Run("MARSH-05 a name registered a second time returns ErrAlreadyRegistered with the name in the message", func(t *testing.T) {
		reg, _ := registered(t)

		for _, second := range []struct {
			title    string
			register func() error
		}{
			{"the same type", func() error {
				_, err := marshaling.Register[orderPlaced](reg, orderPlacedName, marshaling.NewJSON())
				return err
			}},
			{"another type", func() error {
				_, err := marshaling.Register[orderCancelled](reg, orderPlacedName, marshaling.NewJSON())
				return err
			}},
		} {
			err := second.register()
			if !errors.Is(err, marshaling.ErrAlreadyRegistered) {
				t.Errorf("%s: got %v, want ErrAlreadyRegistered", second.title, err)
				continue
			}
			if !strings.Contains(err.Error(), orderPlacedName) {
				t.Errorf("%s: error %q does not contain the name %q", second.title, err, orderPlacedName)
			}
		}
	})

	t.Run("MARSH-06 a name registered a second time with another type keeps the first type", func(t *testing.T) {
		reg, first := registered(t)
		if _, err := marshaling.Register[orderCancelled](reg, orderPlacedName, marshaling.NewJSON()); err == nil {
			t.Fatalf("the second registration returned no error")
		}

		got, err := reg.Unmarshal(orderPlacedName, []byte(`{"order_id":"42","total":10}`))
		if err != nil {
			t.Fatalf("Unmarshal by name: %v", err)
		}
		if diff := cmp.Diff(&orderPlaced{OrderID: "42", Total: 10}, got); diff != "" {
			t.Errorf("the name no longer yields the first type (-want +got):\n%s", diff)
		}

		data, err := first.Marshal(&orderPlaced{OrderID: "42"})
		if err != nil {
			t.Fatalf("the first identifier stopped marshaling: %v", err)
		}
		if diff := cmp.Diff(`{"order_id":"42","items":null,"total":0,"tags":null}`, string(data)); diff != "" {
			t.Errorf("bytes through the first identifier (-want +got):\n%s", diff)
		}
	})
}

// prefixedJSON is a format whose every method reads its own fields, so a nil
// pointer to it panics when called.
type prefixedJSON struct {
	prefix string
	refuse error
}

func (f *prefixedJSON) Marshal(v any) ([]byte, error) {
	data, err := marshaling.JSON{}.Marshal(v)

	return append([]byte(f.prefix), data...), err
}

func (f *prefixedJSON) Unmarshal(data []byte, v any) error {
	return marshaling.JSON{}.Unmarshal(data[len(f.prefix):], v)
}

func (f *prefixedJSON) CheckType(any) error { return f.refuse }

func TestInvalidRegistration(t *testing.T) {
	t.Run("MARSH-14 an empty name returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[orderPlaced](reg, "", marshaling.NewJSON())
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, "", &orderPlaced{})
	})

	t.Run("MARSH-14 a registration with no marshaler returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[orderPlaced](reg, orderPlacedName, nil)
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})
	})

	t.Run("MARSH-14 a nil pointer given as the marshaler returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()
		var format *marshaling.JSON

		_, err := marshaling.Register[orderPlaced](reg, orderPlacedName, format)
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})
	})

	t.Run("MARSH-14 a nil pointer to a format that checks types returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()
		var format *prefixedJSON

		_, err := marshaling.Register[orderPlaced](reg, orderPlacedName, format)
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})
	})

	t.Run("MARSH-21 a pointer type returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[*orderPlaced](reg, orderPlacedName, marshaling.NewJSON())
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})
	})

	t.Run("MARSH-21 an interface type returns ErrInvalidRegistration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[fmt.Stringer](reg, orderPlacedName, marshaling.NewJSON())
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("fmt.Stringer: got %v, want ErrInvalidRegistration", err)
		}
		_, err = marshaling.Register[any](reg, orderPlacedName, marshaling.NewJSON())
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("any: got %v, want ErrInvalidRegistration", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})
	})

	t.Run("MARSH-27 a nil registry given to a registration returns ErrInvalidRegistration", func(t *testing.T) {
		var reg *marshaling.Registry

		if _, err := marshaling.Register[orderPlaced](reg, orderPlacedName, marshaling.NewJSON()); !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("Register: got %v, want ErrInvalidRegistration", err)
		}
		if _, err := marshaling.RegisterKeyed[shipmentDispatched](reg, marshaling.NewJSON()); !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("RegisterKeyed: got %v, want ErrInvalidRegistration", err)
		}
	})
}

func TestFailedRegistration(t *testing.T) {
	t.Run("MARSH-25 the identifier of a failed registration returns ErrUnregistered from marshal and unmarshal", func(t *testing.T) {
		reg, _ := registered(t)
		failed, err := marshaling.Register[orderCancelled](reg, orderPlacedName, marshaling.NewJSON())
		if err == nil {
			t.Fatalf("the second registration of the name returned no error")
		}

		var zero marshaling.Type[orderCancelled]
		for title, typ := range map[string]marshaling.Type[orderCancelled]{"returned by the failure": failed, "zero value": zero} {
			data, err := typ.Marshal(&orderCancelled{OrderID: "42"})
			if !errors.Is(err, marshaling.ErrUnregistered) {
				t.Errorf("%s: Marshal: got %v, want ErrUnregistered", title, err)
			}
			if data != nil {
				t.Errorf("%s: Marshal returned bytes %q", title, data)
			}

			v, err := typ.Unmarshal([]byte(`{"order_id":"42"}`))
			if !errors.Is(err, marshaling.ErrUnregistered) {
				t.Errorf("%s: Unmarshal: got %v, want ErrUnregistered", title, err)
			}
			if v != nil {
				t.Errorf("%s: Unmarshal returned %v", title, v)
			}
		}
	})
}

func TestZeroRegistry(t *testing.T) {
	t.Run("MARSH-29 a zero Registry registers, marshals and unmarshals as a constructed one", func(t *testing.T) {
		var reg marshaling.Registry
		typ, err := marshaling.Register[orderCancelled](&reg, orderCancelledName, marshaling.NewJSON())
		if err != nil {
			t.Fatalf("Register on the zero Registry: %v", err)
		}
		want := orderCancelled{OrderID: "42", Reason: "late"}

		data, err := reg.Marshal(orderCancelledName, &want)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		if diff := cmp.Diff(`{"order_id":"42","reason":"late"}`, string(data)); diff != "" {
			t.Errorf("bytes (-want +got):\n%s", diff)
		}

		byName, err := reg.Unmarshal(orderCancelledName, data)
		if err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if diff := cmp.Diff(&want, byName); diff != "" {
			t.Errorf("value by name (-want +got):\n%s", diff)
		}

		byType, err := typ.Unmarshal(data)
		if err != nil {
			t.Fatalf("Unmarshal through the identifier: %v", err)
		}
		if diff := cmp.Diff(&want, byType); diff != "" {
			t.Errorf("value through the identifier (-want +got):\n%s", diff)
		}
	})
}

// onlyCancelled is a format that encodes orderCancelled and nothing else.
type onlyCancelled struct{ marshaling.JSON }

var errNotCancelled = errors.New("not an orderCancelled")

func (onlyCancelled) CheckType(v any) error {
	if _, ok := v.(*orderCancelled); !ok {
		return errNotCancelled
	}

	return nil
}

func TestTypeChecker(t *testing.T) {
	t.Run("PROTO-03 a format that refuses the type fails the registration and registers nothing", func(t *testing.T) {
		reg := marshaling.New()

		_, err := marshaling.Register[orderPlaced](reg, orderPlacedName, onlyCancelled{})
		if !errors.Is(err, marshaling.ErrInvalidRegistration) {
			t.Errorf("got %v, want ErrInvalidRegistration", err)
		}
		if !errors.Is(err, errNotCancelled) {
			t.Errorf("got %v, want the format's own error to be reachable", err)
		}
		assertUnregistered(t, reg, orderPlacedName, &orderPlaced{})

		if _, err := marshaling.Register[orderCancelled](reg, orderCancelledName, onlyCancelled{}); err != nil {
			t.Errorf("the type the format accepts was refused: %v", err)
		}
	})
}
