package ddd

import (
	"reflect"
	"sync"
)

// plainTypes holds the verdict of every payload type already looked at.
var plainTypes = verdicts{byType: make(typeVerdicts)}

// verdicts holds, for each payload type already looked at, whether it is
// plain data, so that each type is walked once. It is safe for concurrent
// use: mu guards byType. An entry is only added, never changed, and two
// callers that walk the same type at once store the same verdict.
type verdicts struct {
	mu     sync.RWMutex
	byType typeVerdicts
}

// get returns the verdict held for typ, and whether one is held.
func (v *verdicts) get(typ reflect.Type) (plain, held bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	return v.byType.get(typ)
}

// put holds plain as the verdict for typ.
func (v *verdicts) put(typ reflect.Type, plain bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.byType.put(typ, plain)
}

// typeVerdicts maps a payload type to whether it is plain data. It is not
// safe for concurrent use; [verdicts] guards it.
type typeVerdicts map[reflect.Type]bool

// get returns the verdict held for typ, and whether one is held.
func (t typeVerdicts) get(typ reflect.Type) (plain, held bool) {
	plain, held = t[typ]

	return plain, held
}

// put holds plain as the verdict for typ.
func (t typeVerdicts) put(typ reflect.Type, plain bool) {
	t[typ] = plain
}

// isPlainData reports whether the dynamic type of payload, or the type it
// points to when it is a pointer, is plain data: it embeds, at any depth
// of embedded structs, no value of a kind that can be nil: an interface, a
// pointer, a map, a slice, a function, a channel or an unsafe pointer. A
// named field of any kind is free. payload is not nil.
func isPlainData(payload EventNamer) bool {
	typ := reflect.TypeOf(payload)
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if plain, held := plainTypes.get(typ); held {
		return plain
	}

	plain := embedsOnlyValues(typ)
	plainTypes.put(typ, plain)

	return plain
}

// embedsOnlyValues reports whether typ embeds, at any depth of embedded
// structs, no value of a kind that can be nil. A type that is not a struct
// embeds nothing. Named fields are not looked at: only an embedded field
// promotes its methods.
func embedsOnlyValues(typ reflect.Type) bool {
	if typ.Kind() != reflect.Struct {
		return true
	}

	plain := true
	for field := range typ.Fields() {
		plain = plain && isPlainField(field)
	}

	return plain
}

// isPlainField reports whether field promotes no method of a value that
// may be nil: it is a named field, of any kind, or an embedded field whose
// kind cannot be nil (neither an interface, a pointer, a map, a slice, a
// function, a channel nor an unsafe pointer) and that embeds none in turn.
func isPlainField(field reflect.StructField) bool {
	if !field.Anonymous {
		return true
	}

	switch field.Type.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return false
	default:
		return embedsOnlyValues(field.Type)
	}
}
