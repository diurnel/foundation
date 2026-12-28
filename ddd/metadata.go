package ddd

import (
	"maps"
	"slices"
)

// Metadata is the technical context that travels with an event, such as a
// correlation identifier, kept apart from its payload.
type Metadata map[string]any

// Get returns the value stored under key, or nil when there is none.
func (m Metadata) Get(key string) any { return m[key] }

// Set stores value under key, replacing what was there.
//
// Set panics on a nil Metadata, as a write to any nil map does.
func (m Metadata) Set(key string, value any) { m[key] = value }

// Del removes key and its value. It does nothing when key is absent.
func (m Metadata) Del(key string) { delete(m, key) }

// Keys returns every key exactly once, sorted.
func (m Metadata) Keys() []string {
	return slices.Sorted(maps.Keys(m))
}

// clone returns a copy of m that shares no storage with it, never nil.
func (m Metadata) clone() Metadata {
	if m == nil {
		return make(Metadata)
	}

	return maps.Clone(m)
}
