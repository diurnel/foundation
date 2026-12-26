package serdes

import (
	"encoding/json"

	"github.com/diurnel/foundation/registry"
)

type JsonSerde struct {
	r registry.Register
}

var _ registry.Serde = (*JsonSerde)(nil)

func NewJsonSerde(r registry.Register) *JsonSerde {
	return &JsonSerde{r: r}
}

func (c JsonSerde) RegisterTypeOf(v registry.KeyRegister, options ...registry.BuildOption) error {
	return registry.RegisterTypeOf(c.r, v, c.serialize, c.deserialize, options)
}

func (c JsonSerde) RegisterKey(key string, v any, options ...registry.BuildOption) error {
	return registry.RegisterKey(c.r, key, v, c.serialize, c.deserialize, options)
}

func (c JsonSerde) RegisterFactory(key string, fn func() any, options ...registry.BuildOption) error {
	return registry.RegisterFactory(c.r, key, fn, c.serialize, c.deserialize, options)
}

func (JsonSerde) serialize(v any) ([]byte, error) {
	return json.Marshal(v)
}

func (JsonSerde) deserialize(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
