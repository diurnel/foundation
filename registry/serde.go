package registry

type Serde interface {
	RegisterTypeOf(v KeyRegister, options ...BuildOption) error
	RegisterKey(key string, v any, options ...BuildOption) error
	RegisterFactory(key string, fn func() any, options ...BuildOption) error
}
