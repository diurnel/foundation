# Foundation

Independent Go libraries for the technical mechanics of an event-driven service platform: aggregates, event sourcing, asynchronous messaging, transactional inbox and outbox, and sagas.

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

The core derives from the companion code of *Event-Driven Architecture in Golang* by Michael Stack (Packt, 2022). See [NOTICE](NOTICE).

## License

[MIT](LICENSE).
