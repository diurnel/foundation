# DDD

This document gives the reasons behind `ddd` and the details of each part. The package documentation, `go doc github.com/diurnel/foundation/ddd`, states the rules this document starts from: the typed path, the aggregate rule, the command-handler rule, the errors and the panics. The doc comment of each identifier is the reference for that identifier.

## The problem

A domain model needs a few mechanical pieces before any business rule is written: an identity that does not change, a place where an aggregate keeps what happened until it is saved, an event a handler can read without guessing its type, a way to call what listens to an event, and a way to compose rules. Written by hand in each product, they drift apart and repeat the same defects.

`ddd` is the capability package that holds these pieces. It imports no other package of the foundation and performs no I/O: it saves nothing, sends nothing and writes no log.

## An aggregate typed by its events

Everything in the typed path follows from one type parameter, `E`: `Aggregate[E]` records only a payload that implements `E`, `Record` returns an `Event[E]`, an `EventDispatcher[E]` delivers it, and a handler subscribed with `On` receives it as an `Event[P]`, where `P` is the payload type the handler asked for.

```go
// OrderEvent is what an order records.
type OrderEvent interface {
	ddd.EventNamer
	orderEvent()
}

type OrderPlaced struct {
	Total int
}

func (OrderPlaced) EventName() string { return "ordering.OrderPlaced" }
func (OrderPlaced) orderEvent()       {}

type OrderCancelled struct {
	Reason string
	Refund int
}

func (OrderCancelled) EventName() string { return "ordering.OrderCancelled" }
func (OrderCancelled) orderEvent()       {}

func (c OrderCancelled) RefundAmount() int { return c.Refund }
```

### Why `E` is sealed

An interface that only embeds `ddd.EventNamer` is implemented by every payload of every aggregate, so `Record` would accept them all. The unexported marker method, `orderEvent()`, can be declared only in the package that declares `OrderEvent`, so only the payloads of the order are an `OrderEvent`, and the payload of another aggregate fails to compile as an argument of `Record`. The same `E` types the dispatcher and the table of state changes, so the mistake is caught at each of them by the compiler.

### Why the event carries the fact and the identity as fields

A payload carries the data of the fact and nothing else: `OrderPlaced` holds the total, not the ID of the order. The event that wraps it carries the name and the ID of the aggregate that recorded it, in `AggregateName()` and `AggregateID()`, read from a field of the event that `Record` fills. The identity is never read from the metadata: metadata is technical context that a transport may drop or rewrite, and an event that lost its metadata would then lose the aggregate it belongs to. Keeping the identity out of the payload also means a domain method cannot record a payload with the ID of another aggregate.

What a handler receives is that fact, not the whole aggregate: the handler of `OrderPlaced` reads the total from the payload and the order from `AggregateID()`.

## The aggregate and its state changes

A product embeds `ddd.Aggregate[E]` in its own struct. Following the aggregate rule, a domain method validates, records one event and returns it, and the state changes only in a state change of the table:

```go
var (
	ErrAlreadyPlaced = errors.New("order already placed")
	ErrNotPlaced     = errors.New("order not placed")
)

type Order struct {
	ddd.Aggregate[OrderEvent]

	placed    bool
	cancelled bool
	total     int
}

func NewOrder(id string) *Order {
	return &Order{Aggregate: ddd.NewAggregate[OrderEvent](id, "ordering.Order")}
}

var orderStateChanges = ddd.NewStateChanges[OrderEvent](
	ddd.Apply((*Order).placedWith),
	ddd.Apply((*Order).cancelledWith),
)

func (o *Order) ApplyEvent(event ddd.Event[OrderEvent]) error {
	return orderStateChanges.Apply(o, event)
}

func (o *Order) Place(total int) (ddd.Event[OrderEvent], error) {
	if o.placed {
		return nil, ErrAlreadyPlaced
	}

	return o.Record(o, OrderPlaced{Total: total})
}

func (o *Order) Cancel(reason string) (ddd.Event[OrderEvent], error) {
	if !o.placed || o.cancelled {
		return nil, ErrNotPlaced
	}

	return o.Record(o, OrderCancelled{Reason: reason, Refund: o.total})
}

func (o *Order) placedWith(event OrderPlaced) {
	o.placed = true
	o.total = event.Total
}

func (o *Order) cancelledWith(OrderCancelled) {
	o.cancelled = true
}
```

The event `Place` returns is named `ordering.OrderPlaced`, the name its payload gives, and carries `ordering.Order` and the ID of the order in `AggregateName()` and `AggregateID()`.

### Why `Record` applies the event

`Record` gives the event to the `ApplyEvent` of the aggregate it is given, and keeps the event only when `ApplyEvent` returned nil. Three things follow:

- The state is never behind its events. When a domain method returns, the aggregate already holds the state its event describes, so a second domain method called in the same cycle decides on the current state, and an aggregate keeps no event it did not apply.
- A save that is retried applies nothing twice. Every uncommitted event is already applied, so the code that saves the aggregate only writes; it can run again after a failure without changing the state a second time.
- The same `ApplyEvent` serves both paths: `Record` calls it for a new event, and the code that loads an aggregate from its events calls it for each of them, in order, once [restored](#restoring-a-stored-event) with `RestoreEvent`.

The aggregate is given to `Record` as its `EventApplier` rather than stored in the `Aggregate` at construction, so the zero `Aggregate` records and an aggregate is not tied to one pointer of itself.

### Why a table and not a type switch

The architecture this package serves, [diurnel/arch-spec](https://github.com/diurnel/arch-spec), decides that only the aggregate changes its attributes, and that it does so in one method for each event. A `StateChanges` table holds those methods, one entry for each payload type, and `ApplyEvent` delegates to it. A type switch over the payloads would gather every change of the aggregate into one method that grows with each event, and a forgotten case would be silently skipped; the table returns `ErrUnappliedEvent` for a payload it has no entry for, and the state change of each event is a method of its own that a reader finds by name.

An entry, a `StateChange`, is written `ddd.Apply((*Order).placedWith)`: both type arguments are inferred from the method expression. The type argument of `NewStateChanges` is the event type `E`, so an event of another aggregate fails to compile as the argument of `Apply`. An entry of a concrete payload type that does not implement `E` compiles but never matches; an entry of an interface type matches every payload that implements that interface.

### One event, one fact

One event never represents two facts relevant to the business. Each payload type therefore has exactly one state change in the table, and a table in which two entries accept one payload, such as two entries of one payload type, or an entry of an interface and an entry of a payload that implements it, refuses that payload with `ErrAmbiguousStateChange`.

### Not the State pattern

`StateChanges` is not the State pattern of the Gang of Four. No state object is swapped, and the table decides nothing: what a command may do is decided in the domain method, before `Record`. A state change applies a fact that was already decided, validates nothing and returns nothing.

### A rejected command and a negative outcome

A command the aggregate refuses is an error: the domain method returns the error and no event, never calls `Record`, and the aggregate is unchanged. A negative outcome that the business cares about, such as a declined payment, is a fact: the domain method records it as an event, like any other, and returns it with a nil error. The examples `ExampleAggregate_Record_rejected` and `ExampleAggregate_Record_negativeOutcome` show both.

### The uncommitted events

`Aggregate` keeps the **uncommitted events**, the events recorded since the last commit. Two parties touch them, each through its own methods:

| Who | Method | What it does |
| --- | --- | --- |
| The aggregate's own domain methods | `Record(aggregate, payload, metadata...)` | Creates the event, applies it, keeps it at the end of the uncommitted events and returns it. |
| The code that saves the aggregate, outside this package | `UncommittedEvents()` | Returns a copy of them, in the order of recording. |
| The same code, once the save succeeded | `CommitEvents()` | Forgets them. |

Recording delivers nothing. A command handler calls neither of the last two methods: it publishes the event the domain method returned. The example `ExampleAggregate_CommitEvents` shows what the code that saves an aggregate does with them.

`Record` is the only way to add an event, and any code that holds the aggregate can call it, because it is promoted with the other methods. Deciding who may call it is the product's to restrict, for instance by handing other packages an interface that leaves it out.

### Embedding through an unexported alias

Embedding `ddd.Aggregate[E]` by value gives the product's struct an exported field named `Aggregate`. The package forbids changing the ID or the name of an aggregate, but it cannot forbid replacing the whole value: code that holds an `*Order` can write `order.Aggregate = ddd.NewAggregate[OrderEvent](...)` and give the order another identity and no events. A product that wants the compiler to forbid that embeds through an unexported alias:

```go
type aggregate = ddd.Aggregate[OrderEvent]

type Order struct {
	aggregate

	placed bool
	total  int
}

func NewOrder(id string) *Order {
	return &Order{aggregate: ddd.NewAggregate[OrderEvent](id, "ordering.Order")}
}
```

The field is now named `aggregate` and is unexported, so code outside the product's package can neither read nor assign it. The methods are still promoted and exported.

## Entities

An entity is distinguished by its identity, not by its attributes. `Entity` holds an ID, which tells one entity from another, and a name, which says what kind of entity it is, such as `billing.Customer`. Both are fixed by `NewEntity`, with no setter and no exported field. `Equals` compares the ID only, through the interface `IDer`.

## Events

There is one event type, `Event[P]`. `Record` creates the events of an aggregate, and `NewEvent` creates an event that no aggregate recorded, whose `AggregateName()` and `AggregateID()` are empty:

```go
event, err := ddd.NewEvent(OrderPlaced{Total: 250}, ddd.Metadata{"correlation-id": "request-7"})
if err != nil {
	return err
}

fmt.Println(event.EventName())     // ordering.OrderPlaced
fmt.Println(event.Payload().Total) // 250, with no type assertion
```

The ID of an event is a UUID version 7: its first 48 bits are the instant of creation in milliseconds, so IDs sort by the millisecond of creation, and `OccurredAt()` is that same instant. `Metadata` is the technical context that travels with the event, such as a correlation identifier, kept apart from the payload, and is read and written with `Get`, `Set`, `Del` and `Keys`; the package writes no entry of its own into it. `NewEvent`, `Record` and `RestoreEvent` copy the metadata they are given and `Metadata()` returns a copy, so the metadata of an event cannot be changed after it is created. The payload is held as given and the event reads its name from it on each call, so a payload held by pointer changes whenever its holder changes it; this is one more reason a payload is a value that carries data only, with an `EventName` that returns a constant.

`Event[P]` is an interface: a store or an adapter may supply its own implementation.

### Restoring a stored event

`RestoreEvent(payload, record)` rebuilds an event created before from its payload and an `EventRecord`, what a store kept of it: the ID, the aggregate, the metadata and the instant. It creates no ID and reads no clock, and it accepts an ID that is not a UUID version 7, since a store may hold events created elsewhere; a record with no ID or a zero instant is refused with `ErrIncompleteEvent`. A repository that loads an aggregate gives each restored event to its `ApplyEvent`, which changes the state and records nothing; `Record` would record a new event that the next save writes again. The version of an event in its stream is not a field of the event: it belongs to the store, which keeps it beside the row. The example `ExampleRestoreEvent` shows a repository that loads an invoice this way.

## The dispatcher

An `EventDispatcher` delivers the events published on it to the handlers subscribed to it, inside the process, synchronously, in the cycle that published them. It is not a message bus: delivery to other processes belongs to messaging, outside this package.

There is one dispatcher per event type `E`: the events of an `Aggregate[E]` are published on an `EventDispatcher[E]`. A handler is subscribed in one of two ways:

- `On` subscribes a function of `Event[P]` and gives it only the events whose payload is a `P`, with the payload already typed. It chooses by the type of the payload, never by the name of the event. `P` may be an interface that several payload types implement.
- `Subscribe` takes an `EventHandler[E]` and, optionally, event names. Its handler receives each event as an `Event[E]`, which suits a handler that treats every event alike.

```go
domainEvents := ddd.NewEventDispatcher[OrderEvent]()

err := ddd.On(domainEvents, func(ctx context.Context, event ddd.Event[OrderPlaced]) error {
	return reserveStock(ctx, event.AggregateID(), event.Payload().Total)
})
if err != nil {
	return err
}

// Refundable is implemented by the payloads of the order that lead to a refund.
type Refundable interface {
	OrderEvent
	RefundAmount() int
}

err = ddd.On(domainEvents, func(ctx context.Context, event ddd.Event[Refundable]) error {
	return refund(ctx, event.AggregateID(), event.Payload().RefundAmount())
})
if err != nil {
	return err
}

audit := ddd.EventHandlerFunc[OrderEvent](func(ctx context.Context, event ddd.Event[OrderEvent]) error {
	return writeAudit(ctx, event.EventName(), event.AggregateID())
})

err = domainEvents.Subscribe(audit, "ordering.OrderPlaced", "ordering.OrderCancelled")
```

The handler subscribed with `On` holds no type switch and no type assertion. `On` returns `ErrForeignEvent` when a `P` cannot be assigned to `E`; it does so when it is called, which is when the application starts, because Go has no constraint that says one type parameter can be assigned to another.

Subscriptions are wiring, done when the application starts; there is no way to cancel one. The order of delivery, the first error that stops a publish, the context checked before each handler and the nil context are stated in the doc comment of `Publish`. `EventSubscriber` and `EventPublisher` name the two halves, for code that should be given only one of them, such as a command handler that only publishes.

### Partial delivery and the outbox

`Publish` stops at the first handler that returns an error. The handlers before it have already run, and the ones after it have not; the dispatcher undoes nothing. The rule for the code that subscribes handlers follows from that:

- A handler of a domain event does only work that the transaction of the cycle can undo. A failure then rolls everything back, the work of the handlers that had already run included.
- An effect that cannot be undone, such as an e-mail or a message to a broker, is not performed by the handler. The handler records it in an outbox within the same transaction, and it is delivered afterwards, with retries.

The package opens no transaction and keeps no outbox. Both are supplied outside this package.

## A command handler

`Handler[C, R]` is the one shape of the handlers of slices and views: it takes a command or a query of type `C` and returns a result of type `R` and an error, so one helper per transport serves them all. A command handler written as a `HandlerFunc`, following the command-handler rule, is given the publishing half of the dispatcher as `domainEvents`:

```go
type PlaceOrder struct {
	OrderID string
	Total   int
}

type Orders interface {
	Load(ctx context.Context, id string) (*Order, error)
	Save(ctx context.Context, order *Order) error
}

func placeOrder(orders Orders, domainEvents ddd.EventPublisher[OrderEvent]) ddd.HandlerFunc[PlaceOrder, string] {
	return func(ctx context.Context, command PlaceOrder) (string, error) {
		order, err := orders.Load(ctx, command.OrderID)
		if err != nil {
			return "", err
		}

		placed, err := order.Place(command.Total)
		if err != nil {
			return "", err
		}

		if err := orders.Save(ctx, order); err != nil {
			return "", err
		}

		if err := domainEvents.Publish(ctx, placed); err != nil {
			return "", err
		}

		return order.ID(), nil
	}
}
```

`orders.Save` is the code that saves the aggregate: it reads and commits the uncommitted events, and the handler does neither.

## Specification

A `Rule[T]` returns nil when a candidate satisfies it, and the violation otherwise. A `Specification[T]` composes rules, in order, into one decision:

```go
spec := ddd.NewSpecification(emailPresent).And(adult).AndNot(onBlockList, ErrBlocked)

err := spec.SatisfiedBy(signup)
```

`NewSpecification` reports every violation, joined with `errors.Join` when there are several, and suits the validation of input, where the caller wants to see every problem at once. `NewFirstFailureSpecification` reports the first violation alone and calls no later rule added with `And` or `AndNot`, and suits rules that are costly to apply. In both, one violation alone is the error the rule returned, not a wrapper of it.

### Why `Unless` is not a disjunction

`Unless` reads like "or", and it is not one. A boolean "or" joins two neighbouring rules; `Unless` pardons everything that failed before it, whichever rules produced it, and has no effect on the rules added after it:

```go
spec := ddd.NewSpecification(emailPresent).And(adult).Unless(staff)
```

This does not mean "has an email, and is an adult or staff". It means "has an email and is an adult; a member of staff is pardoned for failing either". Write a single rule that holds the "or" when a disjunction between two conditions is what you want. The example `ExampleSpecification_Unless` shows a pardon and a rule after it.

### Why a specification is immutable

`And`, `Unless` and `AndNot` each return a new specification and leave the receiver unchanged, and `SatisfiedBy` only reads it. It is kept so for two reasons:

- A specification can be extended in several ways, each for its own use, and no extension reaches another or the specification it came from.
- One specification serves many candidates from many goroutines, to build on or to evaluate, with no rule about when it is built and no lock.

```go
adults := ddd.NewSpecification(emailPresent).And(adult)
adultStaff := adults.And(staff) // adults is unchanged
```

The cost is the one `append` has: the returned specification must be used, because a call whose result is discarded adds nothing.

## Where a mistake fails

| Mistake | Where it fails |
| --- | --- |
| Recording the payload of another aggregate | Compile time: the payload does not implement `E`. |
| Giving `Record` an applier with no `ApplyEvent` | Compile time: the value is not an `EventApplier[E]`. |
| A payload type with no `EventName()` | Compile time: the type is not an `EventNamer`. |
| An event of another event type given to `Apply` of a `StateChanges` table | Compile time: the table was declared with `NewStateChanges[E]` and `Apply` takes an `Event[E]`. |
| A handler of one type subscribed with `Subscribe` to a dispatcher of another | Compile time: the handler is not an `EventHandler` of the dispatcher's type. |
| Reading a payload as the wrong type | Compile time with `On`: the handler receives an `Event[P]` and `Payload()` returns a `P`. A handler subscribed with `Subscribe` receives an `Event[E]`, and reading one payload type out of it is the handler's own type assertion. |
| A handler subscribed with `On` whose payload type does not belong to the dispatcher | When the application starts: `On` returns `ErrForeignEvent`. |
| A nil payload or an empty event name | Run time: `ErrNilPayload` or `ErrUnnamedEvent`. |
| A record with no ID or a zero instant given to `RestoreEvent` | Run time: `ErrIncompleteEvent`. |
| A nil applier given to `Record` | Run time: `ErrNilApplier`. |
| A payload the table has no state change for, two state changes for, or a nil state change in the table | Run time: `ErrUnappliedEvent`, `ErrAmbiguousStateChange` or `ErrNilStateChange`, the first time such an event is applied. |
| A nil handler given to `Subscribe` or `On` | When the application starts: `Subscribe` or `On` returns `ErrNilHandler`. |
| A nil event or a nil context given to `Publish` | Run time: `ErrNilEvent` or `ErrNilContext`. |
| A specification given a nil rule or a nil violation | Run time: `ErrInvalidSpecification`, when `SatisfiedBy` is called. |

The run-time cases are not caught at compile time because the language cannot express them: whether a value is nil, what a method returns and which entries a table holds are known only when the program runs.

## Errors

Every error the package originates matches one of twelve values under `errors.Is`.

| Error | When |
| --- | --- |
| `ErrNilPayload` | `NewEvent`, `RestoreEvent`, `Record` or `Apply` of a `StateChanges` table is given a nil payload: a nil interface, or a nil pointer, map, slice, function or channel held as the payload; or that `Apply` is given a nil event, or a nil pointer held as the event. Nothing is created, recorded or applied. |
| `ErrUnnamedEvent` | `NewEvent`, `RestoreEvent` or `Record` is given a payload whose `EventName()` returns the empty string. Nothing is created or recorded. |
| `ErrIncompleteEvent` | `RestoreEvent` is given an `EventRecord` whose `ID` is empty or whose `OccurredAt` is the zero time. No event is restored. |
| `ErrNilApplier` | `Record` is given a nil `EventApplier`, or one that holds a nil pointer. Nothing is recorded. |
| `ErrUnappliedEvent` | `Apply` of a `StateChanges` table is given a payload that no entry accepts. No state change is applied, so `Record` keeps nothing. |
| `ErrAmbiguousStateChange` | `Apply` of a `StateChanges` table is given a payload that more than one entry accepts. No state change is applied. |
| `ErrNilStateChange` | `Apply` of a `StateChanges` table that holds an entry built with a nil function, or the zero `StateChange`, is given any non-nil payload. No state change is applied. |
| `ErrNilHandler` | `Subscribe` is given a nil handler, or one that holds a nil function, pointer, map, slice or channel; or `On` is given a nil function. Nothing is subscribed. |
| `ErrForeignEvent` | `On` is given a function of `Event[P]` and a dispatcher of `E` to which a `P` cannot be assigned. Nothing is subscribed. |
| `ErrNilEvent` | `Publish` is given a nil event, or a nil pointer held as an event, anywhere among its events. No handler is called, not even for the events before it. |
| `ErrNilContext` | `Publish` is given a nil context, with or without events. No handler is called. |
| `ErrInvalidSpecification` | `SatisfiedBy` is called on a specification that cannot decide: the zero value, a nil specification, or one built or extended with a nil rule, a nil violation, or a nil pointer held as the violation. No rule is called. |

An error returned by a handler, or by the `ApplyEvent` given to `Record`, is wrapped with the name of the event, so `errors.Is` and `errors.As` still reach it. The cases in which the package panics are listed in the package documentation.

## Testing with `dddtest`

The package `dddtest` holds hand-written fakes. `dddtest.Handler[P]` is an event handler that records the events it is given and returns the error in its field `Err`:

```go
handler := &dddtest.Handler[OrderEvent]{}
if err := domainEvents.Subscribe(handler); err != nil {
	return err
}

// ... run the code under test ...

got := handler.Events() // a copy, in the order received
```

Its zero value is ready, and it is safe for concurrent use apart from `Err`, which is set before the handler is used.

## What the package does not do

- It does not save or load an aggregate, and it keeps no version of one.
- It does not deliver an event outside the process, retry a delivery or remember what it delivered.
- It does not remove a subscription.
- It opens no transaction and keeps no outbox.
- It defines no command, reply or message type. `Handler[C, R]` takes whatever type the product gives it.
- It has no `Must` variants. A library returns errors.
- It writes no log, metric or trace.
