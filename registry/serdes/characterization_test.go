package serdes_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/diurnel/foundation/registry"
	"github.com/diurnel/foundation/registry/serdes"
)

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
