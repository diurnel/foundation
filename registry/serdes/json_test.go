package serdes

import (
	"testing"

	"github.com/diurnel/foundation/registry"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type jsonItem struct {
	Name string `json:"name"`
}

func (j *jsonItem) Key() string {
	return "json.v1"
}

func TestJsonSerde(t *testing.T) {
	reg := registry.New()
	serde := NewJsonSerde(reg)

	t.Run("RegisterTypeOf and Serialize/Deserialize", func(t *testing.T) {
		err := serde.RegisterTypeOf(&jsonItem{})
		require.NoError(t, err)

		item := &jsonItem{Name: "test"}
		data, err := reg.Serialize("json.v1", item)
		require.NoError(t, err)
		assert.Contains(t, string(data), `"name":"test"`)

		v, err := reg.Deserialize("json.v1", data)
		require.NoError(t, err)
		assert.Equal(t, "test", v.(*jsonItem).Name)
	})

	t.Run("RegisterKey", func(t *testing.T) {
		err := serde.RegisterKey("custom", &jsonItem{})
		require.NoError(t, err)

		v, err := reg.Build("custom")
		require.NoError(t, err)
		assert.IsType(t, &jsonItem{}, v)
	})

	t.Run("RegisterFactory", func(t *testing.T) {
		err := serde.RegisterFactory("factory", func() any {
			return &jsonItem{}
		})
		require.NoError(t, err)

		v, err := reg.Build("factory")
		require.NoError(t, err)
		assert.IsType(t, &jsonItem{}, v)
	})
}
