// Package serdes provides JSON and protobuf serialization for the registry.
package serdes

import (
	"encoding/json"

	"github.com/diurnel/foundation/registry"
)

// JsonSerde is a JSON implementation of the Serde interface.
type JsonSerde struct {
	r registry.Register
}

var _ registry.Serde = (*JsonSerde)(nil)

// NewJsonSerde creates a new JsonSerde.
func NewJsonSerde(r registry.Register) *JsonSerde {
	return &JsonSerde{r: r}
}

// RegisterTypeOf registers a type with the registry using JSON serialization.
func (c JsonSerde) RegisterTypeOf(v registry.KeyRegister, options ...registry.BuildOption) error {
	return registry.RegisterTypeOf(c.r, v, c.serialize, c.deserialize, options)
}

// RegisterKey registers a key with the registry using JSON serialization.
func (c JsonSerde) RegisterKey(key string, v any, options ...registry.BuildOption) error {
	return registry.RegisterKey(c.r, key, v, c.serialize, c.deserialize, options)
}

// RegisterFactory registers a factory function with the registry using JSON serialization.
func (c JsonSerde) RegisterFactory(key string, fn func() any, options ...registry.BuildOption) error {
	return registry.RegisterFactory(c.r, key, fn, c.serialize, c.deserialize, options)
}

// serialize serializes a value to JSON bytes.
func (JsonSerde) serialize(v any) ([]byte, error) {
	return json.Marshal(v)
}

// deserialize deserializes JSON bytes to a value.
func (JsonSerde) deserialize(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
