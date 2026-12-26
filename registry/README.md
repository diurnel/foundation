# Registry Package (`pkg/registry`)

The `registry` package provides a flexible and extensible mechanism for type registration, serialization, and object building based on string keys. It is particularly useful in Event Sourcing, Domain-Driven Design (DDD), and messaging systems where you need to dynamically instantiate and hydrate objects from serialized data.

## Features

- **Key-based Registration**: Map string keys to types or factory functions.
- **Pluggable Serialization**: Support for different serialization formats through the `Serde` interface.
- **Built-in Serdes**: Includes implementations for JSON and Protocol Buffers (Proto).
- **Object Building**: Instantiate types by key with support for custom build options.
- **Build Options**: Validate or modify objects during instantiation (e.g., `ValidateImplements`).
- **Error Handling**: Robust error reporting for unregistered keys and duplicate registrations.

## Key Interfaces

### Registry

The core interface for managing registered types and performing serialization/deserialization.

```go
type Registry interface {
    Serialize(key string, v interface{}) ([]byte, error)
    MustSerialize(key string, v interface{}) []byte
    Build(key string, options ...BuildOption) (interface{}, error)
    MustBuild(key string, options ...BuildOption) interface{}
    Deserialize(key string, data []byte, options ...BuildOption) (interface{}, error)
    MustDeserialize(key string, data []byte, options ...BuildOption) interface{}
}
```

### Serde

The interface used to register types into a `Registry` with a specific serialization strategy.

```go
type Serde interface {
    RegisterTypeOf(v Registrable, options ...BuildOption) error
    RegisterKey(key string, v interface{}, options ...BuildOption) error
    RegisterFactory(key string, fn func() interface{}, options ...BuildOption) error
}
```

### Registrable

An optional interface that types can implement to provide their own registration key.

```go
type Registrable interface {
    Key() string
}
```

## Usage

### 1. Initialize the Registry

```go
import "github.com/diurnel/foundation/registry"

reg := registry.New()
```

### 2. Choose and Configure a Serde

#### JSON Serde

```go
import "github.com/diurnel/foundation/registry/serdes"

jsonSerde := serdes.NewJsonSerde(reg)
```

#### Proto Serde (for Google Protocol Buffers)

```go
import "github.com/diurnel/foundation/registry/serdes"

protoSerde := serdes.NewProtoSerde(reg)
```

### 3. Register Types

You can register types in several ways:

#### Using `Registrable` interface

```go
type MyType struct {
    Name string `json:"name"`
}

func (m *MyType) Key() string {
    return "my.type.v1"
}

// Registers using the Key() method
err := jsonSerde.RegisterTypeOf(&MyType{})
```

#### Using an Explicit Key

```go
err := jsonSerde.RegisterKey("custom.key", &MyType{})
```

#### Using a Factory Function

```go
err := jsonSerde.RegisterFactory("factory.key", func() interface{} {
    return &MyType{Name: "default"}
})
```

### 4. Serialize and Deserialize

```go
// Serialize
data, err := reg.Serialize("my.type.v1", &MyType{Name: "Example"})

// Deserialize (automatically instantiates the correct type)
v, err := reg.Deserialize("my.type.v1", data)
myObj := v.(*MyType)
```

### 5. Build Options

Build options allow you to perform actions or validations when an object is instantiated.

#### `ValidateImplements`

Ensures that the built object implements a specific interface.

```go
type MyInterface interface {
    DoSomething()
}

// Registration with validation
err := jsonSerde.RegisterTypeOf(&MyType{}, registry.ValidateImplements((*MyInterface)(nil)))

// This will return an error if MyType does not implement MyInterface
v, err := reg.Build("my.type.v1")
```

## "Must" Methods

For convenience, the `Registry` provides "Must" variants of its methods that panic on error. Use these in initialization code or when you are certain the operation should succeed.

- `MustSerialize`
- `MustBuild`
- `MustDeserialize`

## Package Structure

- `pkg/registry`: Core interfaces and registry implementation.
- `pkg/registry/serdes`: Built-in serialization/deserialization implementations (JSON, Proto).
