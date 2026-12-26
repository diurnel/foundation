package serdes

import (
	"fmt"
	"reflect"

	"google.golang.org/protobuf/proto"

	"github.com/diurnel/foundation/registry"
)

// ProtoSerde is a protobuf implementation of the Serde interface.
type ProtoSerde struct {
	r registry.Register
}

var _ registry.Serde = (*ProtoSerde)(nil)
var protoT = reflect.TypeFor[proto.Message]()

// NewProtoSerde creates a new ProtoSerde.
func NewProtoSerde(r registry.Register) *ProtoSerde {
	return &ProtoSerde{r: r}
}

// RegisterTypeOf registers a type with the registry using protobuf serialization.
func (c ProtoSerde) RegisterTypeOf(v registry.KeyRegister, options ...registry.BuildOption) error {
	if !reflect.TypeOf(v).Implements(protoT) {
		return fmt.Errorf("%T does not implement proto.Message", v)
	}

	return registry.RegisterTypeOf(c.r, v, c.serialize, c.deserialize, options)
}

// RegisterKey registers a key with the registry using protobuf serialization.
func (c ProtoSerde) RegisterKey(key string, v any, options ...registry.BuildOption) error {
	if !reflect.TypeOf(v).Implements(protoT) {
		return fmt.Errorf("%T does not implement proto.Message", v)
	}

	return registry.RegisterKey(c.r, key, v, c.serialize, c.deserialize, options)
}

// RegisterFactory registers a factory function with the registry using protobuf serialization.
func (c ProtoSerde) RegisterFactory(key string, fn func() any, options ...registry.BuildOption) error {
	if v := fn(); v == nil {
		return fmt.Errorf("%s factory returns a nil value", key)
	} else if _, ok := v.(proto.Message); !ok {
		return fmt.Errorf("%s does not implement proto.Message", key)
	}

	return registry.RegisterFactory(c.r, key, fn, c.serialize, c.deserialize, options)
}

// serialize serializes a value to protobuf bytes.
func (ProtoSerde) serialize(v any) ([]byte, error) {
	return proto.Marshal(v.(proto.Message))
}

// deserialize deserializes protobuf bytes to a value.
func (ProtoSerde) deserialize(data []byte, v any) error {
	return proto.Unmarshal(data, v.(proto.Message))
}
