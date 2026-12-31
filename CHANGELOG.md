# Changelog

All notable changes to this repository are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the repository follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The repository has one version number: a release tags every module with it at the same commit.

## Unreleased

### Added

- `marshaling`, a capability package of the core: it turns a value into bytes under a name, and a name and bytes back into a value, through a typed identifier or by name, with JSON as the built-in format.
- `ddd`, a capability package of the core, used by a domain that imports nothing of it: one event type, `Event[P]`, that takes its name from its payload and carries the name and the ID of its aggregate in a field of its own, created by `NewEvent`, and by `NewAggregateEvent` for the fact of an aggregate identified by an `Entity`, as a repository wraps the fact it saves, and rebuilt from what a store kept of it by `RestoreEvent` and an `EventRecord`; `EventDispatcher[E]`, one dispatcher per event type that delivers events in process, with `On` to subscribe a handler by the type of its payload; `Handler`, the one shape for handlers; an immutable `Specification`, composed from business rules; nine sentinel errors: `ErrNilPayload`, `ErrOpaquePayload` for a payload that is not plain data, `ErrUnnamedEvent`, `ErrIncompleteEvent`, `ErrNilHandler`, `ErrForeignEvent`, `ErrNilEvent`, `ErrNilContext` for a nil context given to `Publish`, and `ErrInvalidSpecification`; with `ddd/dddtest`, its hand-written fakes.
- `es`, a persistence model of the core that stores the aggregates of `ddd` as streams of events and rebuilds them by replaying their streams: `NewAggregateRepository` returns a `Repository`, the `AggregateRepository` of an aggregate that is an `Evolver`, whose `Load` returns the aggregate with a `Revision`, a valid one at version 0 for an empty stream, and whose `Save` appends one fact under that revision and returns the event that wraps it; the `EventStore` and `Codec` ports, with `StoredEvent`; `StreamVersionKey`, the metadata key of the version of each event in its stream; `StreamReader`, built by `NewStreamReader`, for projections; the `Option` values `WithMetadata` and `WithSnapshots`; snapshots as a cache of last resort, configured by `NewSnapshots` into `Snapshots` over a `SnapshotStore` that keeps a `StoredSnapshot` per stream, and taken by the handler of `NewSnapshotter` as a reaction to a saved event when a `Policy` built by `EveryEvents`, `OnTerminal` or `AnyPolicy` is satisfied; ten sentinel errors: `ErrConflict`, `ErrBrokenStream`, `ErrNoRevision`, `ErrForeignRevision`, `ErrPointerFact`, `ErrNoAggregate`, `ErrIncompleteRepository`, `ErrIncompleteReader`, `ErrIncompleteSnapshotter` and `ErrUnusableSnapshot`; with `es/estest`, its hand-written test doubles, whose `NewRepository` fails the test of a handler that applied a fact and did not save it, and encodes each fact with `encoding/json` so that a fact JSON cannot round-trip fails the test.
- `protobuf`, an adapter module: the protobuf format for `marshaling`.

## Before the first tag

- Replace the `replace` directive in the `go.mod` of each adapter module by the released version of the core.
