# One Go module per third-party technology

A single module would be simpler to release, but it would put every driver in the dependency graph of someone who only wants `ddd`, and nothing would stop a capability package from importing a driver. We decided that the repository root is the core module, whose only `require` is `go-cmp` for tests, and that each third-party technology (`postgres`, `nats`, `protobuf`, `otel`, `prometheus`, `grpc`) and the kernel is its own module in the same repository with its own tag. This also lets alternative stores such as SQLite or KurrentDB arrive later as new modules, each with its own nuances, without touching the core.

## Considered Options

- One module for everything, as `go.laravel.com` does: rejected, because isolation would depend on review instead of on the compiler.
- One repository per adapter: rejected, because a core interface change would need coordinated pull requests across repositories.

## Consequences

- A change to a core interface is released in the core first, then in each adapter that implements it.
- The repository has one version number: a release tags every module at the same commit with the same number (`v0.3.0`, `postgres/v0.3.0`, `nats/v0.3.0`), so an adapter can receive a new version without having changed.
- After `v1`, an adapter may leave this lockstep if a breaking change concerns it alone.
- `go.work` is used for local development only and is never required by a consumer.
