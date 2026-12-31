# Architecture

The layers of the foundation and the imports allowed between them. The terms are those of [GLOSSARY.md](../../GLOSSARY.md); the rules are those of [AGENTS.md](../../AGENTS.md) and the decisions behind them are in [docs/adr](../adr).

```mermaid
flowchart TB
  subgraph K["Kernel · its own Go module, optional"]
    kernel["kernel + wiring kit"]
  end

  subgraph A["Adapters · one Go module per technology"]
    direction LR
    protobuf
    postgres
    nats
    otel
  end

  subgraph C["Core · one Go module · standard library only"]
    compose["Compose"]

    subgraph PM["Persistence models"]
      direction LR
      es
      crud
    end

    subgraph CAP["Capability packages"]
      direction LR
      ddd
      marshaling
      am
      tm
      sec
    end
  end

  product(["Product"])

  %% allowed
  kernel --> A
  kernel --> C
  protobuf -->|implements the format| marshaling
  postgres -->|implements the store| es
  postgres -->|implements the store| crud
  nats -->|implements the transport| am
  compose --> PM
  compose --> CAP
  es -->|only one| ddd
  crud -->|only one| ddd
  product --> C
  product -. optional .-> kernel

  %% forbidden
  ddd x-.-x|never| es
  am x-.-x|never| ddd

  linkStyle 12,13 stroke:#dc2626,stroke-dasharray:4
```

## Reading the diagram

- A solid arrow is an import the rules allow:
  - the kernel imports anything below it;
  - an adapter imports the capability package or persistence model whose interface it implements;
  - compose imports several capability packages and persistence models;
  - a persistence model imports only the capability package whose model it persists.
- A red dashed line is an example of an import the rules forbid: a capability package never imports a persistence model, and never imports another capability package.
- A product uses the core directly and the kernel only if it chooses to (ADR-0001).
- Some packages are not ported yet, so some of the links are illustrative: `crud`, `am`, `tm`, `sec`, `postgres`, `nats`, `otel`, `compose` and the kernel.
