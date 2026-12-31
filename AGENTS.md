# Agent guidelines: foundation

This repository publishes independent Go libraries. Read [GLOSSARY.md](GLOSSARY.md) and every file in [docs/adr](docs/adr) before changing anything; use the glossary terms exactly.

The architecture this code serves is specified in [diurnel/arch-spec](https://github.com/diurnel/arch-spec). Read its `AGENTS.md` and `docs/architecture/foundations/go/conventions.md` when a task touches a contract.

## Rules

- A capability package MUST AVOID importing another capability package.
- A persistence model MAY import the one capability package whose model it persists, and MUST AVOID importing any other package of the repository; no capability package MUST import a persistence model.
- Non-test code in the core MUST import only the Go standard library.
- An adapter MUST live in its own Go module and MAY import the capability packages or persistence models whose interfaces it implements.
- No package MUST import `kernel`.
- `compose` is the only core package that MAY import several capability packages and persistence models.
- A mistake SHOULD fail at compile time rather than at run time, whenever the API can be shaped to make it so. A check left to run time MUST return a sentinel error for every value a caller can pass, a value built to satisfy the constraint included, and its doc comment MUST say why the compiler cannot make it.
- An API SHOULD use type parameters wherever they fit, in place of `any` with reflection or a type assertion left to the caller.
- Packages live at the repository root, without a `pkg/` directory.
- Each package MUST carry a `doc.go`, an `example_test.go` and, for conceptual material, its own `docs/` directory.
- A change to the exported API or the behaviour of a package MUST update, in the same commit, every part of its documentation that the change makes false or incomplete: doc comments, `doc.go`, `docs/`, `example_test.go`, its row in `README.md` and its entry in `CHANGELOG.md`. `make check` catches the mechanical drift; the `docs-reviewer` agent, run before the commit, catches a sentence that is no longer true.
- Tests MUST use the `testing` package and `go-cmp`.
- A `<package>test` package MUST hold only the hand-written test doubles that other packages use when they test against the package; a double that only the package's own tests use MUST stay in those tests, unexported.
- `make lint` MUST pass before a commit. A lint finding MUST be fixed in the code: a suppression directive (`//nolint`, `//lint:ignore`, `//lint:file-ignore`, `#nosec`) or an exclusion added to `.golangci.yml` to silence a finding MUST NOT be used.

## Porting a package

The packages come from two private products. The second product copied them from the first and both changed afterwards. The maintainer supplies the location of each source and the commit of the copy.

1. Start with a round of questions to the maintainer about this package only: divergences between the two sources, dependencies to cut, names.
2. Work on a branch `port/<package>`, in this order of commits:
   1. the package copied from the first product, tests untouched and green;
   2. what the second product changed since the copy, applied on top; stop and ask where both changed the same lines;
   3. the tests of the behaviour that stays, rewritten with the standard library and `go-cmp` against the code as copied, in commits that change tests only;
   4. the redesign for the foundation, which points those tests at the new API; the tests of behaviour that leaves are deleted with it.
3. Squash into `main` when the package is canonical.
4. A group is done when both products build and pass their tests using it in place of their local copy.

Order: `registry`, `ddd`, `es`, `crud`, `am` with the `protobuf` adapter, `tm`, `sec`, `postgres`, the remaining adapters, `kernel` last.

A commit message has a capitalized imperative subject of 50 characters or less with no period, a blank line, and a body wrapped at 72 characters that says why and what; it carries no `type(scope):` prefix.

A commit, a push, a tag and the creation of the public repository each need the maintainer's explicit request.
