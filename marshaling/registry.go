package marshaling

import (
	"fmt"
	"reflect"
	"sync"
)

// Registry maps a name to a type and the [Format] that encodes it.
//
// Its methods take and return only predeclared and standard library types, so
// another package can declare the interface it needs and receive a *Registry
// without importing this one. A Registry is safe for concurrent use.
type Registry struct {
	mu      sync.RWMutex
	entries map[string]entry
}

type entry struct {
	typ    reflect.Type
	format Format
}

// New returns an empty [Registry]. The zero Registry is empty and usable too.
func New() *Registry {
	return &Registry{entries: make(map[string]entry)}
}

func (r *Registry) lookup(name string) (entry, error) {
	if r == nil {
		return entry{}, fmt.Errorf("%w: %q: the registry is nil", ErrUnregistered, name)
	}

	r.mu.RLock()
	e, ok := r.entries[name]
	r.mu.RUnlock()

	if !ok {
		return entry{}, fmt.Errorf("%w: %q", ErrUnregistered, name)
	}

	return e, nil
}

// Marshal encodes v with the format registered under name.
func (r *Registry) Marshal(name string, v any) ([]byte, error) {
	e, err := r.lookup(name)
	if err != nil {
		return nil, err
	}

	data, err := e.format.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshaling: %q: %w", name, err)
	}

	return data, nil
}

// Unmarshal decodes data into a new value of the type registered under name
// and returns a pointer to it.
func (r *Registry) Unmarshal(name string, data []byte) (any, error) {
	e, err := r.lookup(name)
	if err != nil {
		return nil, err
	}

	v := reflect.New(e.typ).Interface()
	if err := e.format.Unmarshal(data, v); err != nil {
		return nil, fmt.Errorf("marshaling: %q: %w", name, err)
	}

	return v, nil
}
