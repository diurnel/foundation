# Foundation

The reusable technical mechanics of an event-driven service platform, delivered to Go projects as independent libraries.

## Language

**Foundation**:
The set of **Capability packages**, **Adapters** and the **Kernel** published from this repository.
_Avoid_: Framework, platform, toolkit

**Capability package**:
A package that provides one architectural mechanism, such as aggregates, event sourcing or sagas, with its own vocabulary and no knowledge of any other **Capability package**.
_Avoid_: Component, module, pkg

**Core**:
The **Capability packages** and **Compose** taken together, released as one Go module.
_Avoid_: Base, common, shared

**Compose**:
The one package in the **Core** that knows several **Capability packages** and holds the mechanical glue between them.
_Avoid_: Composition, glue, bridge, integration

**Adapter**:
A package that fulfils an interface declared by a **Capability package** using one third-party technology.
_Avoid_: Driver, plugin, provider, integration

**Kernel**:
The optional runtime that starts, connects and stops what an application chose to use, and that no **Capability package** or **Adapter** knows about.
_Avoid_: Runtime, framework, bootstrap, system

**Wiring kit**:
The object the **Kernel** hands to each element of an application so that the element registers itself.
_Avoid_: Container, registry, service locator

**Product**:
An application that consumes the **Foundation** and owns its business behavior.
_Avoid_: App, client, consumer project
