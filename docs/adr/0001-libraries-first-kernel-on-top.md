# Libraries first, with the kernel on top

The Go community tends to reject frameworks, and the foundation must be usable one package at a time. We decided that capability packages and adapters never import the kernel or the wiring kit: those two are the only framework-like part, they sit on top, and an application can ignore them. The non-test code of the core depends only on the Go standard library, so `log/slog`, `errors` and `net/http` replace zerolog, `stackus/errors` and chi there; third-party technologies enter only through adapters.

## Considered Options

- A root package that imports every capability and runs the application from an options struct, as `go.laravel.com` does: rejected, because it forces every consumer to accept the whole runtime.

## Consequences

- The kernel cannot be the place where a capability gets a dependency it needs; each capability declares its own interfaces.
- The source packages being migrated break this rule today (`ddd` imports `registry`, `config` imports `rpc` and `web`, the kernel pulls nine packages), so the redesign step has to undo those links.
