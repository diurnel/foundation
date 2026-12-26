# Changelog

All notable changes to this repository are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the repository follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The repository has one version number: a release tags every module with it at the same commit.

## Unreleased

### Added

- `marshaling`, a capability package of the core: it turns a value into bytes under a name, and a name and bytes back into a value, through a typed identifier or by name, with JSON as the built-in format.
- `protobuf`, an adapter module: the protobuf format for `marshaling`.

## Before the first tag

- Replace the `replace` directive in the `go.mod` of each adapter module by the released version of the core.
