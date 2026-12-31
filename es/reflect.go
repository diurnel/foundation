package es

import "reflect"

// isNil reports whether v is nil, or holds a nil pointer, function, map,
// slice or channel. The compiler cannot refuse such a value, and v == nil
// cannot see it: an interface that holds a typed nil pointer compares
// unequal to nil, and its methods are still called on that pointer.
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

// isPointer reports whether the dynamic type of v is a pointer, nil or not.
// The compiler cannot refuse a pointer where a value is meant: the method
// set of a pointer type holds every method of the type it points to, so it
// satisfies every interface that type does.
func isPointer(v any) bool {
	return reflect.ValueOf(v).Kind() == reflect.Pointer
}
