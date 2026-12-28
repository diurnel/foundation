package ddd

import "reflect"

// IDer is what Equals compares with: anything that has an identity.
type IDer interface {
	// ID returns the identity.
	ID() string
}

// Entity is an object distinguished by its identity, not by its attributes.
//
// The ID and the name are fixed by [NewEntity] and cannot be changed
// afterwards. The zero Entity has an empty ID and an empty name.
type Entity struct {
	id   string
	name string
}

// NewEntity returns an entity with the given ID and name.
func NewEntity(id, name string) Entity {
	return Entity{id: id, name: name}
}

// ID returns the ID the entity was created with.
func (e Entity) ID() string { return e.id }

// Name returns the name the entity was created with.
func (e Entity) Name() string { return e.name }

// Equals reports whether other has the same ID as the entity. The name
// takes no part in the comparison.
//
// Equals returns false when other is nil or holds a nil pointer.
func (e Entity) Equals(other IDer) bool {
	if isNil(other) {
		return false
	}

	return e.id == other.ID()
}

// isNil reports whether v is nil, or holds a nil pointer, function, map,
// slice or channel.
func isNil(v any) bool {
	if v == nil {
		return true
	}

	value := reflect.ValueOf(v)
	switch value.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan, reflect.UnsafePointer:
		return value.IsNil()
	default:
		return false
	}
}
