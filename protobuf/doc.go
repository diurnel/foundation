// Package protobuf is the adapter that provides protobuf as a
// [marshaling.Format].
//
// It lives in its own Go module, so the protobuf library reaches only those who
// import it. Register a generated message type with [NewFormat] and use the
// registry as with any other format:
//
//	blob, err := marshaling.Register[wrapperspb.BytesValue](reg, "storage.Blob", protobuf.NewFormat())
//
// The format encodes generated messages only. Registering a type whose
// pointer is not a proto.Message fails with
// [marshaling.ErrInvalidRegistration]. A message is marshaled through a
// pointer, since a message must not be copied: marshaling one by value fails
// with [marshaling.ErrTypeMismatch].
package protobuf
