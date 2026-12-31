# A persistence model imports the capability package whose model it persists

ADR-0003 left open whether a capability package could stand without importing another, with `es` as the hardest case. `es` stores and rebuilds the aggregates whose facts `ddd` wraps: its repository wraps each fact with `ddd.NewAggregateEvent` when it saves it, rebuilds each stored event with `ddd.RestoreEvent` when it loads it, and returns the typed `ddd.Event[E]` that the handler publishes, so it has no meaning apart from `ddd`. We decided that such a package is a kind of its own, the persistence model: it lives in the core, it MAY import the one capability package whose model it persists and nothing else of the repository, and no capability package imports it. `es` is the first; `crud`, the state-based persistence of the same aggregates, is expected to be the second. ADR-0003 holds for every other pair of capability packages.

## Considered Options

- `es` as a capability package that declares its own minimal interfaces, satisfied structurally by the types of `ddd`: rejected, because `Save` returns a `ddd.Event[E]` that the handler publishes on a `ddd.EventDispatcher[E]`, and an interface that does not name `ddd` cannot be that type; the contract would break in the product, which is what ADR-0003 already rejected.
- `es` reduced to a store of streams and records that knows no aggregate, with the aggregate repository in `compose`: rejected, because the aggregate repository is the mechanism of event sourcing, and the architecture names it `es.AggregateRepository`.

## Consequences

- The import is one-way: `ddd` never imports `es`, and `es` imports neither `marshaling` nor any other capability package; what it needs from outside it declares as a port, as ADR-0001 says.
- Glue between a persistence model and any capability package other than the one it persists still belongs in `compose`, which may import persistence models as it imports capability packages.
- An adapter may import the persistence model whose interface it implements, as `postgres` implements the store of `es`.
