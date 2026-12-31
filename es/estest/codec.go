package estest

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/diurnel/foundation/ddd"
)

// errNameTaken is returned by [codec.Marshal] for a name already encoded
// with another type: the name of a fact is the string its EventName
// returns, so the compiler cannot prove that two fact types never share
// one. errUnknownName is returned by [codec.Unmarshal] for a name that
// Marshal never encoded.
var (
	errNameTaken   = errors.New("estest: the name was encoded with another type")
	errUnknownName = errors.New("estest: the name was not encoded by this codec")
)

// codec is the [es.Codec] of [NewRepository]. It encodes each fact with
// encoding/json, as marshaling.JSON does, and remembers the dynamic type
// of the fact under its name; Unmarshal decodes the data into a new value
// of that type and returns a pointer to it, as *marshaling.Registry does.
// A fact that JSON cannot round-trip, such as one with an unexported
// field, comes back changed here as it would in production, and a replay
// never shares a slice or a map with the fact the handler saved. mu
// guards types. The zero codec is unusable: types must be a made map.
type codec[E ddd.EventNamer] struct {
	mu    sync.Mutex
	types factTypes
}

// Marshal encodes v with [json.Marshal] and, when that succeeds,
// remembers its dynamic type under name. It returns the error of
// json.Marshal for a value JSON cannot encode, and errNameTaken when name
// was encoded with another type before, as a registry refuses a value of
// a type other than the registered one.
func (c *codec[E]) Marshal(name string, v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("estest: encoding %q: %w", name, err)
	}

	if err := c.remember(name, reflect.TypeOf(v)); err != nil {
		return nil, err
	}

	return data, nil
}

// Unmarshal decodes data with [json.Unmarshal] into a new value of the
// type remembered under name and returns a pointer to it. It returns
// errUnknownName when Marshal never encoded name, and the error of
// json.Unmarshal when data does not decode.
func (c *codec[E]) Unmarshal(name string, data []byte) (any, error) {
	typ, err := c.lookup(name)
	if err != nil {
		return nil, err
	}

	v := reflect.New(typ).Interface()
	if err := json.Unmarshal(data, v); err != nil {
		return nil, fmt.Errorf("estest: decoding %q: %w", name, err)
	}

	return v, nil
}

// remember gives typ to name under the lock.
func (c *codec[E]) remember(name string, typ reflect.Type) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.types.remember(name, typ)
}

// lookup returns the type of name under the lock.
func (c *codec[E]) lookup(name string) (reflect.Type, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.types.lookup(name)
}

// factTypes maps the name of a fact to its dynamic type. The zero value
// is nil: lookup works on it and remember needs a made map.
type factTypes map[string]reflect.Type

// remember gives typ to name, or returns errNameTaken when name holds
// another type.
func (f factTypes) remember(name string, typ reflect.Type) error {
	known, ok := f[name]
	if ok && known != typ {
		return fmt.Errorf("%w: %q holds %v, got %v", errNameTaken, name, known, typ)
	}

	f[name] = typ

	return nil
}

// lookup returns the type of name, or errUnknownName.
func (f factTypes) lookup(name string) (reflect.Type, error) {
	typ, ok := f[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", errUnknownName, name)
	}

	return typ, nil
}
