# Marshaling

## The problem

A stored event or a received message arrives as a name and bytes. Go cannot create a type from its name, so something has to know which type each name stands for and how its bytes are encoded. Without that, every reader writes a type switch.

`marshaling` is the capability package that holds this knowledge. It turns a value into bytes under a name, and a name and bytes back into a value. It does nothing else.

## The model: name, type, format

A `Registry` maps a **name** to a **type** and a **format**.

- The name is a string the product chooses, such as `ordering.OrderPlaced`. It is what gets stored or sent beside the bytes.
- The type is a Go type that is neither a pointer nor an interface. You register `OrderPlaced`, never `*OrderPlaced`.
- The format is the encoding. `JSON` ships with the package. Others come from the product or from an adapter.

A name is registered once and never replaced or removed. A `Registry` is safe for concurrent use, and its zero value is usable.

```go
reg := marshaling.New()
placed, err := marshaling.Register[OrderPlaced](reg, "ordering.OrderPlaced", marshaling.NewJSON())
```

A type that has the method `Key() string`, the interface `Keyed`, can name itself. `RegisterKeyed[OrderPlaced](reg, format)` registers it under the string `Key` returns. The method may have a value or a pointer receiver.

## Two ways to marshal and unmarshal

### The typed identifier

A registration returns a `Type[T]`, the typed identifier of that registration.

```go
data, err := placed.Marshal(&OrderPlaced{OrderID: "42"}) // takes a *OrderPlaced
order, err := placed.Unmarshal(data)                      // returns a *OrderPlaced
```

Passing a value of another type does not compile, and the result needs no type assertion. Use the identifier wherever the code knows the type: the code that emits an event, a handler for one message, a test.

`Name()` returns the registered name, to store or send beside the bytes.

### The by-name path

Some code holds only a name: a loop that reads a store, a subscriber that receives any message. It uses the methods of `Registry`.

```go
data, err := reg.Marshal("ordering.OrderPlaced", &order) // v is a T or a non-nil *T
v, err := reg.Unmarshal("ordering.OrderPlaced", data)    // v is a *OrderPlaced held as any
```

`Unmarshal` always returns a pointer to a new value of the registered type.

`UnmarshalAs[T]` is the by-name read without the assertion. `T` is the pointer to the registered type or an interface that pointer implements:

```go
event, err := marshaling.UnmarshalAs[Event](reg, name, data)
```

The two by-name methods use only predeclared and standard library types in their signatures. Another package can therefore declare the interface it needs and receive a `*Registry` without importing `marshaling`:

```go
type Marshaling interface {
	Marshal(name string, v any) ([]byte, error)
	Unmarshal(name string, data []byte) (any, error)
}
```

The identifier delegates to the by-name path, so both return the same bytes and values.

## Plugging in a format

A format implements `Format`, which embeds the two halves `Marshaler` and `Unmarshaler`:

```go
type Marshaler interface {
	Marshal(v any) ([]byte, error)
}

type Unmarshaler interface {
	Unmarshal(data []byte, v any) error
}

type Format interface {
	Marshaler
	Unmarshaler
}
```

`Unmarshal` receives a pointer to a new zero value of the registered type. `Marshal` receives what the caller passed: a value of the type or a non-nil pointer to it. A format may accept only the pointer and return an error for the value. A `Registry` calls a format from several goroutines at once, so a format must be safe for concurrent use.

A format that encodes only some types also implements `TypeChecker`:

```go
type TypeChecker interface {
	CheckType(v any) error
}
```

Registration calls `CheckType` once, with a pointer to a zero value of the type. If it returns an error, the registration fails and nothing is registered. The mistake shows when the application starts, not when the first value is marshaled.

The core imports only the standard library, so a format that needs a third-party library lives in an adapter, a Go module of its own. The `protobuf` adapter is one.

## Errors

Every error the package originates matches one of four values under `errors.Is`. Its message carries the name.

| Error | When |
| --- | --- |
| `ErrInvalidRegistration` | A registration with a nil registry, an empty name, a nil format, a pointer or interface type, or a type the format's `CheckType` refuses. Nothing is registered. |
| `ErrAlreadyRegistered` | A name is registered a second time, with the same type or another. The first registration stays. |
| `ErrUnregistered` | A value is marshaled or bytes are unmarshaled under a name that was never registered, on a nil registry, or through the identifier a failed registration returned. |
| `ErrTypeMismatch` | The value marshaled is neither the registered type nor a pointer to it, or is a nil pointer or an untyped nil. Also when `UnmarshalAs` is asked for a type the pointer to the registered type neither is nor implements. |

An error returned by a format is wrapped with the name. It matches none of the four unless the format wrapped one itself, and `errors.As` reaches the format's own error, such as a `*json.SyntaxError`.

The package returns an error for invalid input and never panics.

## What the package does not do

- It does not build a value by name with options. It only marshals and unmarshals.
- It has no `Must` variants. A library returns errors.
- It does not remove or replace a registration.
- It does not make JSON strict: unknown fields are accepted, as `encoding/json` does by default. It knows nothing of schema evolution or upcasting.
- It defines no envelope around the bytes. The name travels however the caller decides.
- It writes no log, metric or trace, and performs no I/O.
