package marshaling

import "reflect"

// Register introduces T under name, encoded with f, and returns the typed
// identifier of the registration.
func Register[T any](r *Registry, name string, f Format) (Type[T], error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.entries[name] = entry{typ: reflect.TypeFor[T](), format: f}

	return Type[T]{name: name, registry: r}, nil
}
