# Agent guidelines: foundation

This repository publishes independent Go libraries. Read [GLOSSARY.md](GLOSSARY.md) and every file in [docs/adr](docs/adr) before changing anything; use the glossary terms exactly.

The architecture this code serves is specified in [diurnel/arch-spec](https://github.com/diurnel/arch-spec). Read its `AGENTS.md` and `docs/architecture/foundations/go/conventions.md` when a task touches a contract.

## Rules

- A capability package MUST AVOID importing another capability package.
- Non-test code in the core MUST import only the Go standard library.
- An adapter MUST live in its own Go module and MAY import the capability packages whose interfaces it implements.
- No package MUST import `kernel`.
- `compose` is the only core package that MAY import several capability packages.
- Packages live at the repository root, without a `pkg/` directory.
- Each package MUST carry a `doc.go`, an `example_test.go` and, for conceptual material, its own `docs/` directory.
- Tests MUST use the `testing` package and `go-cmp`; test doubles are hand-written fakes in a `<package>test` package.

## Porting a package

The packages come from two private products. The second product copied them from the first and both changed afterwards. The maintainer supplies the location of each source and the commit of the copy.

1. Start with a round of questions to the maintainer about this package only: divergences between the two sources, dependencies to cut, names.
2. Work on a branch `port/<package>`, in this order of commits:
   1. the package copied from the first product, tests untouched and green;
   2. what the second product changed since the copy, applied on top; stop and ask where both changed the same lines;
   3. the redesign for the foundation;
   4. the tests converted from `testify` and `mockery` to the standard library, `go-cmp` and fakes, in commits that change tests only.
3. Squash into `main` when the package is canonical.
4. A group is done when both products build and pass their tests using it in place of their local copy.

Order: `registry`, `ddd`, `es`, `crud`, `am` with the `protobuf` adapter, `tm`, `sec`, `postgres`, the remaining adapters, `kernel` last.

A commit, a push, a tag and the creation of the public repository each need the maintainer's explicit request.
