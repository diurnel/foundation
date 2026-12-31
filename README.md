<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.png">
    <img src="docs/assets/logo-light.png" alt="diurnel/foundation: solid by design, invisible to your domain" width="640">
  </picture>
</p>

<h3 align="center">Your domain is the product. The plumbing should already be solved.</h3>

Event-driven systems rarely fail in the domain. They fail in the plumbing: two writers that silently overwrite each other, an event saved but never published, a message processed twice, a saga stuck halfway, an aggregate that cannot be tested without a database. Every team rebuilds that plumbing, and most get it subtly wrong.

Foundation is that plumbing, written once, in Go, for systems built with **Domain-Driven Design**, **event sourcing**, **CQRS** and **event-driven messaging**, and designed slice by slice with **Event Modeling**:

- **Your domain imports nothing of it.** Aggregates are plain Go types with no base struct, tags or framework types. They can be read, tested and moved on their own.
- **Mistakes fail at compile time.** Type parameters tie a revision to its events and a handler to the event it receives. What the compiler cannot catch returns a named error instead of a panic.
- **Concurrency is never silent.** Every save checks the version it loaded, and a stale write returns `ErrConflict`.
- **Tests catch what production would.** The test doubles round-trip every event through JSON, and fail the test of a handler that changed an aggregate and never saved it.
- **Take one package, not a framework.** The core depends only on the Go standard library and fits the stack you already have.

A command handler, start to finish:

```go
invoice, revision, err := invoices.Load(ctx, command.InvoiceID) // rebuilt from its stream
paid, err := invoice.Pay()                                       // the domain decides and returns the fact
event, err := invoices.Save(ctx, revision, paid)                 // appended only if nobody wrote since Load
err = domainEvents.Publish(ctx, event)                           // projections and policies react
```

### What it covers

| Concern | Status |
| --- | --- |
| Aggregates, domain events, specifications, one handler shape for commands and queries | available: `ddd` |
| Event-sourced repositories with optimistic concurrency, stream readers for projections, snapshots | available: `es` |
| Serialization of events by name (JSON, protobuf) | available: `marshaling`, `protobuf` |
| State-based repositories, for aggregates that do not need a history | planned |
| Asynchronous messaging: streams, subscriptions, integration events | planned |
| Transactional outbox and inbox: publish after commit, process each message once | planned |
| Sagas: orchestration, compensation and durable progress | planned |
| PostgreSQL and other adapters | planned |
| An optional runtime: modules, graceful shutdown and telemetry | planned |

> **Status: in extraction.** The packages are being moved here from two private products, one at a time. Nothing is released yet, and the API will change without notice until `v1.0.0`.

## Not a framework

Each capability package stands alone. It has its own vocabulary, depends only on the Go standard library and knows no other package of this repository, so you can use one without accepting the rest, inside whatever framework you already have.

- **Capability packages** provide one mechanism each.
- **Persistence models** store and rebuild the model of one capability package, and import that package only.
- **`compose`** holds the mechanical glue between capability packages, for those who use several.
- **Adapters** implement the interfaces of a capability package with one third-party technology. Each adapter is its own Go module, so its dependencies reach only those who import it.
- **`kernel`** is an optional runtime that starts, connects and stops an application. Nothing else imports it.

The terms are defined in the [glossary](GLOSSARY.md), and the reasons are in the [decision records](docs/adr).

## Packages

| Package | Kind | What it does |
| --- | --- | --- |
| [`marshaling`](marshaling) | Capability package, core | Turns a value into bytes under a name, and a name and bytes back into a value. |
| [`ddd`](ddd) | Capability package, core | Typed events that wrap the facts of an aggregate whose domain imports nothing of the foundation, dispatched in process, one shape for handlers, and specifications composed from business rules. |
| [`es`](es) | Persistence model, core | Stores the aggregates of `ddd` as streams of events and rebuilds them by replaying their streams, with the version carried in a revision, an optimistic check on each save, and snapshots as a cache of last resort. |
| [`protobuf`](protobuf) | Adapter module | The protobuf format for `marshaling`. |

## Development

The tasks are in the [Makefile](Makefile) and run over every Go module of the repository. `make help` lists them.

- `make lint` runs [golangci-lint](https://golangci-lint.run) with the rules of [`.golangci.yml`](.golangci.yml) and checks the formatting, without rewriting anything. It needs golangci-lint v2 on the `PATH`. A finding is fixed in the code: suppression directives such as `//nolint` are not accepted, and a repository test fails on any of them. It then runs [strictly](https://github.com/diurnel/strictly), the design checker, once over the whole repository, with the axioms written out in [`.strictly.yaml`](.strictly.yaml). It needs `strictly` on the `PATH`, installed with `go install github.com/diurnel/strictly/cmd/strictly@latest` (Go 1.27 or newer), or another build given with `make lint STRICTLY=<path>`. `make strictly` runs that check alone.
- `make check` runs the lint, the build and the tests with the race detector.
- The [`check` workflow](.github/workflows/check.yml) runs `make check` on every pull request and on every push to `main`, with the versions of golangci-lint and strictly it pins.
- `make install-githooks` makes git run [`.githooks/pre-commit`](.githooks/pre-commit) in your clone, which refuses a commit that fails `make lint` or does not build.

## Versioning

The repository has one version number. A release tags every module with it at the same commit.

## Origin

Foundation stands on two books:

- *Event-Driven Architecture in Golang* by Michael Stack (Packt, 2022). The core derives from its companion code. See [NOTICE](NOTICE).
- *Understanding Eventsourcing* by Martin Dilger (2024), on Event Modeling and event sourcing. It shapes how a system is cut into slices, and why a snapshot is a cache of last resort.

## License

[MIT](LICENSE).
