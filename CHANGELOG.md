# Changelog

All notable changes to this repository are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the repository follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The repository has one version number: a release tags every module with it at the same commit.

## Unreleased

### Added

- `marshaling`, a capability package of the core: it turns a value into bytes under a name, and a name and bytes back into a value, through a typed identifier or by name, with JSON as the built-in format.
- `ddd`, a capability package of the core: entities; `Aggregate[E]`, an aggregate typed by the events it records, whose `Record(to, payload, metadata...)` creates the event, applies it through the `ApplyEvent` of the `EventApplier` it is given, keeps it only once applied and returns it; `StateChanges`, the table through which an aggregate changes its state, built with `NewStateChanges[E]` from `StateChange` entries written with `Apply`, one unexported method of the aggregate for each payload type; one event type, `Event[P]`, that takes its name from its payload and carries the name and the ID of its aggregate in a field of its own, created by `NewEvent` and `Record` and rebuilt from what a store kept of it by `RestoreEvent` and an `EventRecord`; `EventDispatcher[E]`, one dispatcher per event type that delivers events in process, with `On` to subscribe a handler by the type of its payload; `Handler`, the one shape for handlers; an immutable `Specification`, composed from business rules; twelve sentinel errors: `ErrNilPayload`, `ErrUnnamedEvent`, `ErrIncompleteEvent`, `ErrNilApplier`, `ErrUnappliedEvent`, `ErrAmbiguousStateChange`, `ErrNilStateChange`, `ErrNilHandler`, `ErrForeignEvent`, `ErrNilEvent`, `ErrNilContext` for a nil context given to `Publish`, and `ErrInvalidSpecification`; with `ddd/dddtest`, its hand-written fakes.
- `protobuf`, an adapter module: the protobuf format for `marshaling`.

## Before the first tag

- Replace the `replace` directive in the `go.mod` of each adapter module by the released version of the core.
