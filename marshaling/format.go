package marshaling

import "encoding/json"

// Marshaler turns a value into bytes.
type Marshaler interface {
	Marshal(v any) ([]byte, error)
}

// Unmarshaler fills the value v points to from bytes.
type Unmarshaler interface {
	Unmarshal(data []byte, v any) error
}

// Format is one encoding, such as JSON. A [Registry] calls a Format from
// several goroutines at once, so it must be safe for concurrent use.
type Format interface {
	Marshaler
	Unmarshaler
}

// TypeChecker is an optional part of a [Format] that encodes only some
// types. Registration calls CheckType once, with a pointer to a zero value of
// the type, and fails with [ErrInvalidRegistration] when it returns an error.
type TypeChecker interface {
	CheckType(v any) error
}

// JSON is the [Format] of the standard library's encoding/json, with its
// default behaviour.
type JSON struct{}

// NewJSON returns the JSON [Format].
func NewJSON() JSON { return JSON{} }

// Marshal returns what [json.Marshal] returns for v.
func (JSON) Marshal(v any) ([]byte, error) { return json.Marshal(v) }

// Unmarshal decodes data into v as [json.Unmarshal] does.
func (JSON) Unmarshal(data []byte, v any) error { return json.Unmarshal(data, v) }
