package registry

import (
	"fmt"
)

type (
	// UnregisteredKey is the error returned when a key is not registered.
	UnregisteredKey string
	// AlreadyRegisteredKey is the error returned when a key is already registered.
	AlreadyRegisteredKey string
)

// Error returns the error message for an unregistered key.
func (key UnregisteredKey) Error() string {
	return fmt.Sprintf("nothing has been registered with the key `%s`", string(key))
}

// Error returns the error message for an already registered key.
func (key AlreadyRegisteredKey) Error() string {
	return fmt.Sprintf("something with the key `%s` has already been registered", string(key))
}
