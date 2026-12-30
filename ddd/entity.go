package ddd

// Entity is the identity of an object distinguished by its identity, not
// by its attributes: an ID, which tells one object from another, and a
// name, which says what kind of object it is.
//
// [NewAggregateEvent] takes the Entity of the aggregate whose fact it
// wraps. The ID and the name are fixed by [NewEntity] and cannot be
// changed afterwards. The zero Entity has an empty ID and an empty name.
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
