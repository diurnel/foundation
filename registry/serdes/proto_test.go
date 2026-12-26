package serdes

import (
	"testing"

	"github.com/diurnel/foundation/registry"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type protoItem struct {
	wrapperspb.BytesValue
}

func (p *protoItem) Key() string {
	return "proto.v1"
}

func TestProtoSerde(t *testing.T) {
	reg := registry.New()
	serde := NewProtoSerde(reg)

	t.Run("RegisterTypeOf and Serialize/Deserialize", func(t *testing.T) {
		err := serde.RegisterTypeOf(&protoItem{})
		require.NoError(t, err)

		item := &protoItem{}
		item.Value = []byte("test-payload")

		data, err := reg.Serialize("proto.v1", item)
		require.NoError(t, err)
		assert.NotEmpty(t, data)

		v, err := reg.Deserialize("proto.v1", data)
		require.NoError(t, err)
		assert.IsType(t, &protoItem{}, v)
		assert.Equal(t, []byte("test-payload"), v.(*protoItem).Value)
	})

	t.Run("RegisterTypeOf Non-Proto Message", func(t *testing.T) {
		type nonProto struct{ registry.KeyRegister }

		err := serde.RegisterTypeOf(&nonProto{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "does not implement proto.Message")
	})

	t.Run("RegisterKey", func(t *testing.T) {
		err := serde.RegisterKey("custom-proto", &wrapperspb.BytesValue{})
		require.NoError(t, err)

		v, err := reg.Build("custom-proto")
		require.NoError(t, err)
		assert.IsType(t, &wrapperspb.BytesValue{}, v)
	})

	t.Run("RegisterFactory", func(t *testing.T) {
		err := serde.RegisterFactory("factory-proto", func() any {
			return &wrapperspb.BytesValue{}
		})
		require.NoError(t, err)

		v, err := reg.Build("factory-proto")
		require.NoError(t, err)
		assert.IsType(t, &wrapperspb.BytesValue{}, v)
	})

	t.Run("RegisterFactory Errors", func(t *testing.T) {
		err := serde.RegisterFactory("nil", func() any { return nil })
		assert.Error(t, err)

		err = serde.RegisterFactory("non-proto", func() any { return &jsonItem{} })
		assert.Error(t, err)
	})
}
