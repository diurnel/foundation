# Each capability has its own vocabulary and is connected explicitly

Status: accepted.

The source packages share the nouns of `ddd` (`Event`, `Command`, `Reply`, `Metadata`), so `am`, `es`, `sec` and `crud` all import it. We decided that no capability package imports another: each one declares its own types, in its own terms, and where two meet the connection is written as explicit code. Mechanical glue lives in `compose`; a business translation, such as a domain event becoming an integration event, lives in the product's slice; the wiring kit only registers what listens to what. This lets a capability be used alone, including inside another framework. A persistence model is not a capability package: it stores and rebuilds the model of one capability package and imports that package, as ADR-0005 records.

This concerns the nouns that cross between capabilities, such as an event or a command. A capability that needs a service from outside still declares the port it consumes in its own terms, as ADR-0001 says, and whatever wires the application supplies an implementation.

## Considered Options

- Keep `ddd` as the shared vocabulary that others import: rejected for now, because it makes `ddd` a prerequisite of every other capability.
- Declare identical interfaces in each package and rely on structural typing: rejected, because the contract would exist in no import and would break in the product, far from its cause.
- A versioned table of allowed imports checked in CI: suspended until the hypothesis is tested.

## Consequences

- An adapter may import the capability packages or the persistence models whose interfaces it implements.
- A product writes more connection code than it does today; `compose` exists to keep that to the business-specific part.
