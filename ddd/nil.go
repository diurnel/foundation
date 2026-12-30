package ddd

import "reflect"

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
