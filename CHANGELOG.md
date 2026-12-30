# Changelog

All notable changes to this repository are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the repository follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The repository has one version number: a release tags every module with it at the same commit.

## Unreleased

### Added

- `marshaling`, a capability package of the core: it turns a value into bytes under a name, and a name and bytes back into a value, through a typed identifier or by name, with JSON as the built-in format.
- `ddd`, a capability package of the core, used by a domain that imports nothing of it: one event type, `Event[P]`, that takes its name from its payload and carries the name and the ID of its aggregate in a field of its own, created by `NewEvent`, and by `NewAggregateEvent` for the fact of an aggregate identified by an `Entity`, as a repository wraps the fact it saves, and rebuilt from what a store kept of it by `RestoreEvent` and an `EventRecord`; `EventDispatcher[E]`, one dispatcher per event type that delivers events in process, with `On` to subscribe a handler by the type of its payload; `Handler`, the one shape for handlers; an immutable `Specification`, composed from business rules; nine sentinel errors: `ErrNilPayload`, `ErrOpaquePayload` for a payload that is not plain data, `ErrUnnamedEvent`, `ErrIncompleteEvent`, `ErrNilHandler`, `ErrForeignEvent`, `ErrNilEvent`, `ErrNilContext` for a nil context given to `Publish`, and `ErrInvalidSpecification`; with `ddd/dddtest`, its hand-written fakes.
- `protobuf`, an adapter module: the protobuf format for `marshaling`.

## Before the first tag

- Replace the `replace` directive in the `go.mod` of each adapter module by the released version of the core.
