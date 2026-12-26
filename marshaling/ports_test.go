package marshaling_test

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/diurnel/foundation/marshaling"
)

// byNameMarshaling is the port another package would declare for itself: its
// signatures use only predeclared and standard library types, so declaring it
// needs no import of marshaling.
type byNameMarshaling interface {
	Marshal(name string, v any) ([]byte, error)
	Unmarshal(name string, data []byte) (any, error)
}

func TestPort(t *testing.T) {
	t.Run("MARSH-16 a Registry satisfies an interface declared elsewhere with standard library types only", func(t *testing.T) {
		reg, _ := registered(t)

		var port byNameMarshaling = reg

		want := placedOrder()
		wantBytes, err := json.Marshal(&want)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}

		data, err := port.Marshal(orderPlacedName, &want)
		if err != nil {
			t.Fatalf("Marshal through the interface: %v", err)
		}
		if diff := cmp.Diff(string(wantBytes), string(data)); diff != "" {
			t.Errorf("bytes through the interface (-want +got):\n%s", diff)
		}

		got, err := port.Unmarshal(orderPlacedName, data)
		if err != nil {
			t.Fatalf("Unmarshal through the interface: %v", err)
		}
		if diff := cmp.Diff(&want, got); diff != "" {
			t.Errorf("value through the interface (-want +got):\n%s", diff)
		}
	})
}

// The assignment is also checked without running anything.
var _ byNameMarshaling = (*marshaling.Registry)(nil)
