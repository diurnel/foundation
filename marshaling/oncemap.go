package marshaling

import "sync"

// onceMap is a map safe for concurrent use whose keys are written once: a
// second write of a key is refused and the first value stays. The zero
// onceMap is empty and usable. It must not be copied after first use.
type onceMap[K comparable, V any] struct {
	values sync.Map // K -> V
}

// load returns the value stored under key.
func (m *onceMap[K, V]) load(key K) (V, bool) {
	stored, ok := m.values.Load(key)
	if !ok {
		var zero V

		return zero, false
	}

	value, ok := stored.(V)
	if !ok {
		var zero V

		return zero, false
	}

	return value, true
}

// store saves value under key and reports false, changing nothing, when the
// key is already taken.
func (m *onceMap[K, V]) store(key K, value V) bool {
	_, taken := m.values.LoadOrStore(key, value)

	return !taken
}
