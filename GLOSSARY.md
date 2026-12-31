# Foundation

The reusable technical mechanics of an event-driven service platform, delivered to Go projects as independent libraries.

## Language

**Foundation**:
The set of **Capability packages**, **Persistence models**, **Adapters** and the **Kernel** published from this repository.
_Avoid_: Framework, platform, toolkit

**Capability package**:
A package that provides one architectural mechanism, such as aggregates, event sourcing or sagas, with its own vocabulary and no knowledge of any other **Capability package**.
_Avoid_: Component, module, pkg

**Persistence model**:
A package of the **Core** that stores and rebuilds the model of one **Capability package**, the only one it knows.
_Avoid_: Persistence layer, repository package

**Core**:
The **Capability packages**, the **Persistence models** and **Compose** taken together, released as one Go module.
_Avoid_: Base, common, shared

**Compose**:
The one package in the **Core** that knows several **Capability packages** and **Persistence models** and holds the mechanical glue between them.
_Avoid_: Composition, glue, bridge, integration

**Adapter**:
A package that fulfils an interface declared by a **Capability package** or a **Persistence model** using one third-party technology.
_Avoid_: Driver, plugin, provider, integration

**Kernel**:
The optional runtime that starts, connects and stops what an application chose to use, and that no **Capability package**, **Persistence model** or **Adapter** knows about.
_Avoid_: Runtime, framework, bootstrap, system

**Wiring kit**:
The object the **Kernel** hands to each element of an application so that the element registers itself.
_Avoid_: Container, registry, service locator

**Product**:
An application that consumes the **Foundation** and owns its business behavior.
_Avoid_: App, client, consumer project
