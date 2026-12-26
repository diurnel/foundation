// Package marshaling turns a value into bytes under a name, and a name and
// bytes back into a value.
//
// A stored event or a received message arrives as a name and bytes, and Go
// cannot create a type from its name. A [Registry] holds what is missing: for
// each name, the type and the [Format] that encodes it. A type is introduced
// once, with [Register] under an explicit name or with [RegisterKeyed] under
// the name the type gives itself.
//
// # Two ways to use it
//
// A registration returns a typed identifier, [Type]. Its Marshal takes a *T
// and its Unmarshal returns a *T, so a value of another type does not compile
// and the caller writes no type assertion. Prefer it wherever the code knows
// the type.
//
// The by-name methods, [Registry.Marshal] and [Registry.Unmarshal], are for
// callers that hold only a name, such as code that reads a store or a queue.
// Their signatures use only predeclared and standard library types, so
// another package can declare the interface it needs and receive a *Registry
// without importing this package. [UnmarshalAs] is the by-name read that
// returns the value as the type the caller asks for.
//
// Both ways share one code path and return the same bytes and values.
//
// # Formats
//
// [JSON] is the format of encoding/json with its default behaviour. Any other
// encoding is a [Format] supplied by the caller or by an adapter module. A
// format that encodes only some types also implements [TypeChecker], and the
// registration of a type it refuses fails.
//
// # Errors
//
// Every error the package originates matches one of four values under
// [errors.Is], and its message carries the name when there is one:
//
//   - [ErrInvalidRegistration]: a registration with no registry, an empty
//     name, no format, a pointer or interface type, or a type the format
//     refuses. Nothing is registered.
//   - [ErrAlreadyRegistered]: a second registration of a name. The first one
//     stays.
//   - [ErrUnregistered]: a name that no registration introduced, a nil
//     registry, or the identifier a failed registration returned.
//   - [ErrTypeMismatch]: a value that is neither the registered type nor a
//     non-nil pointer to it, or a type asked of [UnmarshalAs] that the
//     pointer to the registered type neither is nor implements.
//
// An error returned by a format is wrapped, so [errors.As] reaches it. The
// package never panics on invalid input.
package marshaling
