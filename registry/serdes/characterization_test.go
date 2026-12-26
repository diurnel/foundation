package serdes_test

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/diurnel/foundation/registry"
	"github.com/diurnel/foundation/registry/serdes"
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

const orderPlacedName = "ordering.OrderPlaced"

func placedOrder() orderPlaced {
	return orderPlaced{
		OrderID: "42",
		Items:   []item{{SKU: "A-1", Quantity: 2}, {SKU: "B-7", Quantity: 1}},
		Total:   129.9,
	}
}

func TestJSON(t *testing.T) {
	reg := registry.New()
	if err := serdes.NewJsonSerde(reg).RegisterKey(orderPlacedName, &orderPlaced{}); err != nil {
		t.Fatalf("RegisterKey: %v", err)
	}

	t.Run("MARSH-01 marshals to the bytes json.Marshal returns", func(t *testing.T) {
		value := placedOrder()
		want, err := json.Marshal(&value)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		got, err := reg.Serialize(orderPlacedName, &value)
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		if diff := cmp.Diff(string(want), string(got)); diff != "" {
			t.Errorf("bytes differ from encoding/json (-want +got):\n%s", diff)
		}
	})

	t.Run("MARSH-02 unmarshals bytes of json.Marshal into a new pointer equal to the original", func(t *testing.T) {
		want := placedOrder()
		data, err := json.Marshal(&want)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		first, err := reg.Deserialize(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		if diff := cmp.Diff(&want, first); diff != "" {
			t.Errorf("value differs from the original (-want +got):\n%s", diff)
		}

		second, err := reg.Deserialize(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Deserialize, second call: %v", err)
		}
		if first.(*orderPlaced) == second.(*orderPlaced) {
			t.Errorf("two calls returned the same pointer; each must return a new value")
		}
	})
}

func TestProtobuf(t *testing.T) {
	const name = "storage.Blob"

	reg := registry.New()
	if err := serdes.NewProtoSerde(reg).RegisterKey(name, &wrapperspb.BytesValue{}); err != nil {
		t.Fatalf("RegisterKey: %v", err)
	}

	t.Run("PROTO-02 unmarshals bytes of proto.Marshal into a message equal to the original", func(t *testing.T) {
		want := wrapperspb.Bytes([]byte("payload"))
		data, err := proto.Marshal(want)
		if err != nil {
			t.Fatalf("proto.Marshal: %v", err)
		}

		got, err := reg.Deserialize(name, data)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
			t.Errorf("message differs from the original (-want +got):\n%s", diff)
		}
	})
}
