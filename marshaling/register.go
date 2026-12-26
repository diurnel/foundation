package marshaling

import (
	"fmt"
	"reflect"
)

// Keyed is a type that names itself.
type Keyed interface {
	Key() string
}

// Register introduces T under name, encoded with f, and returns the typed
// identifier of the registration.
//
// T is the type itself, never a pointer to it or an interface. A name is
// registered once: a second registration fails with [ErrAlreadyRegistered]
// and leaves the first in place. When Register fails, the identifier it
// returns answers every call with [ErrUnregistered].
func Register[T any](r *Registry, name string, f Format) (Type[T], error) {
	if err := r.register(name, reflect.TypeFor[T](), f); err != nil {
		return Type[T]{}, err
	}

	return Type[T]{name: name, registry: r}, nil
}

// RegisterKeyed is [Register] under the name T gives itself. The Key method
// may have a value or a pointer receiver.
func RegisterKeyed[T any, PT interface {
	*T
	Keyed
}](r *Registry, f Format) (Type[T], error) {
	return Register[T](r, PT(new(T)).Key(), f)
}

func (r *Registry) register(name string, t reflect.Type, f Format) error {
	switch {
	case r == nil:
		return fmt.Errorf("%w: the registry is nil", ErrInvalidRegistration)
	case name == "":
		return fmt.Errorf("%w: the name of %v is empty", ErrInvalidRegistration, t)
	case f == nil:
		return fmt.Errorf("%w: %q has no format", ErrInvalidRegistration, name)
	case holdsNil(f):
		return fmt.Errorf("%w: %q has no format: it is a nil %T", ErrInvalidRegistration, name, f)
	case t.Kind() == reflect.Pointer, t.Kind() == reflect.Interface:
		return fmt.Errorf("%w: %q: %v is a pointer or an interface, register the type itself", ErrInvalidRegistration, name, t)
	}

	if err := checkType(f, t); err != nil {
		return fmt.Errorf("%w: %q: %w", ErrInvalidRegistration, name, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, taken := r.entries[name]; taken {
		return fmt.Errorf("%w: %q", ErrAlreadyRegistered, name)
	}

	if r.entries == nil {
		r.entries = make(map[string]entry)
	}

	r.entries[name] = entry{typ: t, format: f}

	return nil
}

// checkType asks f, when it is a [TypeChecker], whether it encodes t.
func checkType(f Format, t reflect.Type) error {
	checker, ok := f.(TypeChecker)
	if !ok {
		return nil
	}

	return checker.CheckType(reflect.New(t).Interface())
}

// holdsNil reports whether f is a non-nil interface whose value is nil, such
// as a nil pointer: a format that would panic when called.
func holdsNil(f Format) bool {
	v := reflect.ValueOf(f)

	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice, reflect.Interface, reflect.UnsafePointer:
		return v.IsNil()
	default:
		return false
	}
}
