package marshaling

// Type is the identifier of one registration. It marshals and unmarshals T
// without a name or a type assertion, so a value of another type does not
// compile. Only [Register] and [RegisterKeyed] return a usable one.
type Type[T any] struct {
	name     string
	registry *Registry
}

// Name returns the name T was registered under.
func (t Type[T]) Name() string { return t.name }

// Marshal encodes v as [Registry.Marshal] does under the identifier's name.
func (t Type[T]) Marshal(v *T) ([]byte, error) {
	return t.registry.Marshal(t.name, v)
}

// Unmarshal decodes data as [Registry.Unmarshal] does under the identifier's
// name.
func (t Type[T]) Unmarshal(data []byte) (*T, error) {
	v, err := t.registry.Unmarshal(t.name, data)
	if err != nil {
		return nil, err
	}

	return v.(*T), nil
}
