package marshaling

import (
	"fmt"
	"reflect"
)

// Registry maps a name to a type and the [Format] that encodes it.
//
// Its methods take and return only predeclared and standard library types, so
// another package can declare the interface it needs and receive a *Registry
// without importing this one. A Registry is safe for concurrent use and must
// not be copied after first use.
type Registry struct {
	entries onceMap[string, entry]
}

type entry struct {
	typ    reflect.Type
	format Format
}

// New returns an empty [Registry]. The zero Registry is empty and usable too.
func New() *Registry {
	return &Registry{}
}

func (r *Registry) lookup(name string) (entry, error) {
	if r == nil {
		return entry{}, fmt.Errorf("%w: %q: the registry is nil", ErrUnregistered, name)
	}

	e, ok := r.entries.load(name)
	if !ok {
		return entry{}, fmt.Errorf("%w: %q", ErrUnregistered, name)
	}

	return e, nil
}

// Marshal encodes v with the format registered under name. v is a value of
// the registered type or a non-nil pointer to one; anything else fails with
// [ErrTypeMismatch]. A format may itself accept only the pointer.
func (r *Registry) Marshal(name string, v any) ([]byte, error) {
	e, err := r.lookup(name)
	if err != nil {
		return nil, err
	}

	return e.marshal(name, v)
}

// Unmarshal decodes data into a new value of the type registered under name
// and returns a pointer to it.
func (r *Registry) Unmarshal(name string, data []byte) (any, error) {
	e, err := r.lookup(name)
	if err != nil {
		return nil, err
	}

	return e.unmarshal(name, data)
}

// marshal encodes v, a value of the entry's type or a non-nil pointer to one.
func (e entry) marshal(name string, v any) ([]byte, error) {
	if err := e.check(name, v); err != nil {
		return nil, err
	}

	data, err := e.format.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshaling: %q: %w", name, err)
	}

	return data, nil
}

// check reports whether v is a value of the entry's type or a non-nil pointer
// to one, failing with [ErrTypeMismatch] otherwise.
func (e entry) check(name string, v any) error {
	t := reflect.TypeOf(v)
	if t == e.typ {
		return nil
	}

	if t != reflect.PointerTo(e.typ) {
		return fmt.Errorf("%w: %q is registered for %v, got %v", ErrTypeMismatch, name, e.typ, t)
	}

	if reflect.ValueOf(v).IsNil() {
		return fmt.Errorf("%w: %q is registered for %v, got a nil %v", ErrTypeMismatch, name, e.typ, t)
	}

	return nil
}

// unmarshal decodes data into a new value of the entry's type.
func (e entry) unmarshal(name string, data []byte) (any, error) {
	v := reflect.New(e.typ).Interface()
	if err := e.format.Unmarshal(data, v); err != nil {
		return nil, fmt.Errorf("marshaling: %q: %w", name, err)
	}

	return v, nil
}

// UnmarshalAs is [Registry.Unmarshal] returning the value as T, which is the
// pointer to the registered type or an interface that pointer implements.
// Any other T fails with [ErrTypeMismatch].
func UnmarshalAs[T any](r *Registry, name string, data []byte) (T, error) {
	var zero T

	v, err := r.Unmarshal(name, data)
	if err != nil {
		return zero, err
	}

	t, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("%w: %q holds %T, asked for %v", ErrTypeMismatch, name, v, reflect.TypeFor[T]())
	}

	return t, nil
}
