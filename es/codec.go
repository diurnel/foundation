package es

// Codec encodes the payload of an event under its name and decodes it
// back. Its method set is the one of *marshaling.Registry, which satisfies
// it without es importing marshaling. An implementation must be safe for
// concurrent use: one repository serves every request.
type Codec interface {
	// Marshal encodes v, the payload of an event, under name.
	Marshal(name string, v any) ([]byte, error)
	// Unmarshal decodes data, encoded under name, into a new value. It may
	// return the value or a pointer to it: a [StreamReader] dereferences a
	// pointer before it uses the value. It returns any because one Codec
	// serves every aggregate, so the compiler cannot check the type; the
	// StreamReader checks it when it reads the stream and reports
	// [ErrBrokenStream] for a value that is not a fact of the aggregate.
	Unmarshal(name string, data []byte) (any, error)
}
