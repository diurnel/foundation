package registry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockInterface interface {
	Mock()
}

type havingMock struct{}

func (m *havingMock) Mock() {}

type missingMock struct{}

func TestValidateImplements(t *testing.T) {
	t.Run("Valid implementation", func(t *testing.T) {
		reg := New()
		err := RegisterKey(reg, "mock", &havingMock{}, nil, nil, []BuildOption{
			ValidateImplements((*mockInterface)(nil)),
		})
		require.NoError(t, err)

		v, err := reg.Build("mock")
		require.NoError(t, err)
		assert.NotNil(t, v)
	})

	t.Run("Invalid implementation", func(t *testing.T) {
		reg := New()
		err := RegisterKey(reg, "non-mock", &missingMock{}, nil, nil, []BuildOption{
			ValidateImplements((*mockInterface)(nil)),
		})
		require.NoError(t, err)

		v, err := reg.Build("non-mock")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "does not implement")
		assert.Nil(t, v)
	})

	t.Run("Panic if not an interface", func(t *testing.T) {
		assert.Panics(t, func() {
			ValidateImplements(&havingMock{})
		})
	})
}
