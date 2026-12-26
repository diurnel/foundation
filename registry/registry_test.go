package registry

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testRegistrable struct {
	Name string `json:"name"`
}

func (t *testRegistrable) Key() string {
	return "test.v1"
}

func TestRegistry(t *testing.T) {
	t.Run("RegisterTypeOf and Build", func(t *testing.T) {
		reg := New()
		err := RegisterKey(reg, "test", &testRegistrable{}, nil, nil, nil)
		require.NoError(t, err)

		v, err := reg.Build("test")
		require.NoError(t, err)
		assert.IsType(t, &testRegistrable{}, v)
	})

	t.Run("RegisterTypeOf Duplicate Key", func(t *testing.T) {
		reg := New()
		err := RegisterKey(reg, "test", &testRegistrable{}, nil, nil, nil)
		require.NoError(t, err)

		err = RegisterKey(reg, "test", &testRegistrable{}, nil, nil, nil)
		assert.Error(t, err)
		assert.ErrorIs(t, err, AlreadyRegisteredKey("test"))
	})

	t.Run("Build Unregistered Key", func(t *testing.T) {
		reg := New()
		v, err := reg.Build("unknown")
		assert.Error(t, err)
		assert.ErrorIs(t, err, UnregisteredKey("unknown"))
		assert.Nil(t, v)
	})

	t.Run("Serialize and Deserialize", func(t *testing.T) {
		reg := New()
		serializer := func(v any) ([]byte, error) {
			return []byte("data"), nil
		}
		deserializer := func(d []byte, v any) error {
			v.(*testRegistrable).Name = string(d)

			return nil
		}

		err := RegisterKey(reg, "test", &testRegistrable{}, serializer, deserializer, nil)
		require.NoError(t, err)

		data, err := reg.Serialize("test", &testRegistrable{Name: "foo"})
		require.NoError(t, err)
		assert.Equal(t, []byte("data"), data)

		v, err := reg.Deserialize("test", []byte("bar"))
		require.NoError(t, err)
		assert.Equal(t, "bar", v.(*testRegistrable).Name)
	})

	t.Run("Must Methods", func(t *testing.T) {
		reg := New()
		serializer := func(v any) ([]byte, error) { return []byte("ok"), nil }
		deserializer := func(d []byte, v any) error { return nil }
		_ = RegisterKey(reg, "test", &testRegistrable{}, serializer, deserializer, nil)

		assert.NotPanics(t, func() {
			reg.MustSerialize("test", &testRegistrable{})
			reg.MustBuild("test")
			reg.MustDeserialize("test", []byte("ok"))
		})

		assert.Panics(t, func() {
			reg.MustBuild("unknown")
		})
	})
}

func TestRegistration(t *testing.T) {
	t.Run("RegisterTypeOf with KeyRegister", func(t *testing.T) {
		reg := New()
		err := RegisterTypeOf(reg, &testRegistrable{}, nil, nil, nil)
		require.NoError(t, err)

		v, err := reg.Build("test.v1")
		require.NoError(t, err)
		assert.IsType(t, &testRegistrable{}, v)
	})

	t.Run("RegisterTypeOf with Nil Pointer KeyRegister", func(t *testing.T) {
		reg := New()
		err := RegisterTypeOf(reg, (*testRegistrable)(nil), nil, nil, nil)
		require.NoError(t, err)

		v, err := reg.Build("test.v1")
		require.NoError(t, err)
		assert.IsType(t, &testRegistrable{}, v)
	})

	t.Run("RegisterFactory", func(t *testing.T) {
		reg := New()
		err := RegisterFactory(reg, "test", func() any {
			return &testRegistrable{}
		}, nil, nil, nil)
		require.NoError(t, err)

		v, err := reg.Build("test")
		require.NoError(t, err)
		assert.IsType(t, &testRegistrable{}, v)
	})

	t.Run("RegisterFactory Errors", func(t *testing.T) {
		reg := New()
		err := RegisterFactory(reg, "nil", func() any { return nil }, nil, nil, nil)
		assert.Error(t, err)

		err = RegisterFactory(reg, "non-ptr", func() any { return testRegistrable{} }, nil, nil, nil)
		assert.Error(t, err)
	})
}

func TestBuildOptions(t *testing.T) {
	t.Run("Build with Options", func(t *testing.T) {
		reg := New()
		option := func(v any) error {
			v.(*testRegistrable).Name = "initialized"

			return nil
		}
		err := RegisterKey(reg, "test", &testRegistrable{}, nil, nil, []BuildOption{option})
		require.NoError(t, err)

		v, err := reg.Build("test")
		require.NoError(t, err)
		assert.Equal(t, "initialized", v.(*testRegistrable).Name)
	})

	t.Run("Build with Extra Options", func(t *testing.T) {
		reg := New()
		err := RegisterKey(reg, "test", &testRegistrable{}, nil, nil, nil)
		require.NoError(t, err)

		extraOption := func(v any) error {
			v.(*testRegistrable).Name = "extra"

			return nil
		}
		v, err := reg.Build("test", extraOption)
		require.NoError(t, err)
		assert.Equal(t, "extra", v.(*testRegistrable).Name)
	})

	t.Run("Option Error", func(t *testing.T) {
		reg := New()
		errOption := func(v any) error { return errors.New("failed") }
		err := RegisterKey(reg, "test", &testRegistrable{}, nil, nil, []BuildOption{errOption})
		require.NoError(t, err)

		v, err := reg.Build("test")
		assert.Error(t, err)
		assert.Nil(t, v)
	})
}
