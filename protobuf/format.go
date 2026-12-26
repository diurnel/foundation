package protobuf

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/diurnel/foundation/marshaling"
)

// Format is the protobuf [marshaling.Format]. It encodes generated messages
// only, and only through a pointer, since a message must not be copied.
type Format struct{}

// NewFormat returns the protobuf [Format].
func NewFormat() Format { return Format{} }

// Marshal returns what [proto.Marshal] returns for the message v.
func (Format) Marshal(v any) ([]byte, error) {
	m, ok := v.(proto.Message)
	if !ok {
		return nil, notMessage(v)
	}

	return proto.Marshal(m)
}

// Unmarshal decodes data into the message v as [proto.Unmarshal] does.
func (Format) Unmarshal(data []byte, v any) error {
	m, ok := v.(proto.Message)
	if !ok {
		return notMessage(v)
	}

	return proto.Unmarshal(data, m)
}

// CheckType refuses, at registration, a type that is not a message.
func (Format) CheckType(v any) error {
	if _, ok := v.(proto.Message); !ok {
		return fmt.Errorf("protobuf: %T is not a proto.Message", v)
	}

	return nil
}

func notMessage(v any) error {
	return fmt.Errorf("%w: protobuf: %T is not a proto.Message, pass a pointer to the message", marshaling.ErrTypeMismatch, v)
}
