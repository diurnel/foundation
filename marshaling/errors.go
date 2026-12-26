package marshaling

import "errors"

var (
	// ErrUnregistered reports a name that no registration introduced.
	ErrUnregistered = errors.New("marshaling: name is not registered")

	// ErrAlreadyRegistered reports a second registration of a name. The
	// first one stays.
	ErrAlreadyRegistered = errors.New("marshaling: name is already registered")

	// ErrInvalidRegistration reports a registration that cannot be used: no
	// registry, an empty name, no format, or a type that is a pointer or an
	// interface.
	ErrInvalidRegistration = errors.New("marshaling: invalid registration")
)
