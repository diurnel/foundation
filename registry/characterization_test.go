package registry_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/registry"
)

type placed struct {
	OrderID string `json:"order_id"`
}

type cancelled struct {
	OrderID string `json:"order_id"`
	Reason  string `json:"reason"`
}

func unmarshalJSON(data []byte, v any) error { return json.Unmarshal(data, v) }

func TestNames(t *testing.T) {
	const name = "ordering.OrderPlaced"

	t.Run("a name registered twice returns an error that contains it and keeps the first type", func(t *testing.T) {
		reg := registry.New()
		if err := registry.RegisterKey(reg, name, &placed{}, json.Marshal, unmarshalJSON, nil); err != nil {
			t.Fatalf("first RegisterKey: %v", err)
		}

		err := registry.RegisterKey(reg, name, &cancelled{}, json.Marshal, unmarshalJSON, nil)
		if err == nil {
			t.Fatalf("second RegisterKey returned no error")
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not contain the name %q", err, name)
		}

		got, err := reg.Deserialize(name, []byte(`{"order_id":"42"}`))
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		if diff := cmp.Diff(&placed{OrderID: "42"}, got); diff != "" {
			t.Errorf("the name no longer yields the first type (-want +got):\n%s", diff)
		}
	})

	t.Run("marshaling under a name never registered returns no bytes and an error that contains it", func(t *testing.T) {
		data, err := registry.New().Serialize(name, &placed{OrderID: "42"})
		if err == nil {
			t.Fatalf("Serialize returned no error")
		}
		if data != nil {
			t.Errorf("Serialize returned bytes %q with an error", data)
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not contain the name %q", err, name)
		}
	})

	t.Run("unmarshaling under a name never registered returns no value and an error that contains it", func(t *testing.T) {
		v, err := registry.New().Deserialize(name, []byte(`{"order_id":"42"}`))
		if err == nil {
			t.Fatalf("Deserialize returned no error")
		}
		if v != nil {
			t.Errorf("Deserialize returned %v with an error", v)
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not contain the name %q", err, name)
		}
	})
}
