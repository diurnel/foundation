package marshaling

import "errors"

var (
	// ErrUnregistered reports a name that no registration introduced.
	ErrUnregistered = errors.New("marshaling: name is not registered")

	// ErrAlreadyRegistered reports a second registration of a name. The
	// first one stays.
	ErrAlreadyRegistered = errors.New("marshaling: name is already registered")

	// ErrTypeMismatch reports a value, or a type asked for, that is not the
	// type registered under the name. A nil pointer is refused with it too.
	ErrTypeMismatch = errors.New("marshaling: type mismatch")

	// ErrInvalidRegistration reports a registration that cannot be used: no
	// registry, an empty name, no format, a type that is a pointer or an
	// interface, or a type its format refuses.
	ErrInvalidRegistration = errors.New("marshaling: invalid registration")
)
