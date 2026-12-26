package registry

import (
	"fmt"
	"reflect"
)

// RegisterTypeOf registers a type with the given Register using its associated key derived from the KeyRegister interface.
// It supports nil pointers by constructing a new instance to derive the key if necessary.
// Parameters include a Register, KeyRegister value, Serializer, Deserializer, and optionally build options.
// Returns an error if registration fails.
func RegisterTypeOf(reg Register, v KeyRegister, s Serializer, d Deserializer, os []BuildOption) error {
	var key string

	t := reflect.TypeOf(v)

	switch {
	case t.Kind() == reflect.Ptr && reflect.ValueOf(v).IsNil():
		key = reflect.New(t.Elem()).Interface().(KeyRegister).Key()
	default:
		key = v.Key()
	}

	return RegisterKey(reg, key, v, s, d, os)
}

// RegisterKey registers a type with the given Register using the given key.
// It supports nil pointers by constructing a new instance to derive the key if necessary.
// Parameters include a Register, key string, value interface{}, Serializer, Deserializer, and optionally build options.
// Returns an error if registration fails.
func RegisterKey(reg Register, key string, v any, s Serializer, d Deserializer, os []BuildOption) error {
	t := reflect.TypeOf(v)

	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	return reg.register(key, func() any {
		return reflect.New(t).Interface()
	}, s, d, os)
}

// RegisterFactory registers a factory function for creating values of the given key.
func RegisterFactory(reg Register, key string, fn func() any, s Serializer, d Deserializer, os []BuildOption) error {
	if v := fn(); v == nil {
		return fmt.Errorf("factory for item `%s` returns a nil value", key)
	}

	if t := reflect.TypeOf(fn()); t.Kind() != reflect.Ptr {
		return fmt.Errorf("factory for item `%s` does not return a pointer receiver", key)
	}

	return reg.register(key, fn, s, d, os)
}
