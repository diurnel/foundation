# DDD

This document gives the reasons behind `ddd` and the details of each part. The package documentation, `go doc github.com/diurnel/foundation/ddd`, states the rules this document starts from: the domain that imports nothing of the foundation, the typed path, the command-handler rule, the errors and the panics. The doc comment of each identifier is the reference for that identifier.

## The problem

A domain model is used through a few mechanical pieces: an event a handler can read without guessing its type, which says which aggregate it belongs to, a way to call what listens to an event, and a way to compose rules. Written by hand in each product, they drift apart and repeat the same defects.

`ddd` is the capability package that holds these pieces. It imports no other package of the foundation and performs no I/O: it saves nothing, sends nothing and writes no log.

## The domain imports nothing of the foundation

The domain package of a product declares its aggregates and their facts in plain Go and imports nothing of the foundation. A type of the foundation inside the domain would tie the domain to how it is saved, and changing one would mean changing the other. `ddd` therefore offers no aggregate to embed: the aggregate is the product's own struct, and `ddd` starts where a fact leaves the domain.

### Facts and their sealed interface

A fact is a struct that carries the data of what happened and an `EventName` that returns a constant. The facts of an aggregate share an interface with an unexported `evolve` method:

```go
// OrderEvent is a fact of an order.
type OrderEvent interface {
	EventName() string
	evolve(o *Order)
}

type OrderPlaced struct {
	Total int
}

func (OrderPlaced) EventName() string  { return "ordering.OrderPlaced" }
func (p OrderPlaced) evolve(o *Order) { o.placedWith(p) }

type OrderCancelled struct {
	Reason string
	Refund int
}

func (OrderCancelled) EventName() string  { return "ordering.OrderCancelled" }
func (c OrderCancelled) evolve(o *Order) { o.cancelledWith(c) }

func (c OrderCancelled) RefundAmount() int { return c.Refund }
```

The unexported method can be declared only in the package that declares `OrderEvent`, so only the facts of the order are an `OrderEvent`: the fact of another aggregate fails to compile where an `OrderEvent` is expected, in the domain, in `Publish` and in a handler given to `Subscribe`; a handler given to `On` for a payload outside `OrderEvent`, or for an interface wider than `OrderEvent` such as `any`, is refused with `ErrForeignEvent` when the application starts. `OrderEvent` has the method set of `ddd.EventNamer` without naming it, so it is the type argument of `NewAggregateEvent` and of the dispatcher with no import in the domain.

### Why the fact calls the aggregate

`evolve` does not assign the fields of the order: it calls an unexported method of the order, which does. The order owns every assignment, and a fact knows only which method applies it. This is double dispatch: the call `fact.evolve(o)` chooses the method by the type of the fact, with no type switch. A fact with no `evolve` is not an `OrderEvent`, so a fact whose state change was forgotten does not compile.

### A domain method applies its fact and returns it

A domain method validates, applies the fact it decided through a local `record` and returns the fact:

```go
var (
	ErrAlreadyPlaced = errors.New("order already placed")
	ErrNotPlaced     = errors.New("order not placed")
)

type Order struct {
	id        string
	placed    bool
	cancelled bool
	total     int
}

func NewOrder(id string) *Order {
	return &Order{id: id}
}

func (o *Order) Place(total int) (OrderEvent, error) {
	if o.placed {
		return nil, ErrAlreadyPlaced
	}

	return o.record(OrderPlaced{Total: total}), nil
}

func (o *Order) Cancel(reason string) (OrderEvent, error) {
	if !o.placed || o.cancelled {
		return nil, ErrNotPlaced
	}

	return o.record(OrderCancelled{Reason: reason, Refund: o.total}), nil
}

// Evolve applies a fact decided before, such as one restored from a store.
func (o *Order) Evolve(fact OrderEvent) { fact.evolve(o) }

func (o *Order) record(fact OrderEvent) OrderEvent {
	fact.evolve(o)

	return fact
}

func (o *Order) placedWith(fact OrderPlaced) {
	o.placed = true
	o.total = fact.Total
}

func (o *Order) cancelledWith(OrderCancelled) {
	o.cancelled = true
}
```

Applying the fact before returning it keeps the state current: when a domain method returns, the order already holds the state its fact describes, so a second domain method called in the same cycle decides on that state. The repository that saves the order only writes the fact; it applies nothing, and a save that is retried changes nothing twice.

`Evolve` is the exported door the repository uses when it loads an aggregate: it gives each stored fact to `Evolve`, in order, once [restored](#restoring-a-stored-event) with `RestoreEvent`. `Evolve` validates nothing and decides nothing, since the fact was decided when it was first returned.

The identity of an entity inside an aggregate, such as a line of an order, is assigned by the domain method and carried in the fact, never created while a fact is applied, so every replay rebuilds the same entities.

### A rejected command and a negative outcome

A command the aggregate refuses is an error: the domain method returns the error and no fact, applies nothing, and the aggregate is unchanged. A negative outcome that the business cares about, such as a declined payment, is a fact: the domain method applies it and returns it with a nil error, like any other. The examples `ExampleNewAggregateEvent_rejected` and `ExampleNewAggregateEvent_negativeOutcome` show both.

## The event of an aggregate

`NewAggregateEvent(aggregate, payload, metadata...)` wraps a fact into an `Event[P]` of its aggregate: its `AggregateName()` and `AggregateID()` are the name and the ID of the `Entity` it is given. It is what a repository calls when it saves the fact a domain method returned. It checks the payload as `NewEvent` does, then refuses an `Entity` whose ID or name is empty, the zero `Entity` among them, with `ErrIncompleteEvent`:

```go
placed, err := order.Place(250)
if err != nil {
	return err
}

event, err := ddd.NewAggregateEvent(ddd.NewEntity("order-42", "ordering.Order"), placed)
if err != nil {
	return err
}

fmt.Println(event.EventName())   // ordering.OrderPlaced
fmt.Println(event.AggregateID()) // order-42
```

`Place` returns the fact as an `OrderEvent`, so the event is an `Event[OrderEvent]` and is published on an `EventDispatcher[OrderEvent]`. The example `ExampleNewAggregateEvent` shows an accepted command wrapped this way.

### Why the event carries the identity as a field

A fact carries the data of what happened and nothing else: `OrderPlaced` holds the total, not the ID of the order. The event that wraps it carries the name and the ID of the aggregate, in `AggregateName()` and `AggregateID()`, read from a field of the event that `NewAggregateEvent` fills. The identity is never read from the metadata: metadata is technical context that a transport may drop or rewrite, and an event that lost its metadata would then lose the aggregate it belongs to. Keeping the identity out of the fact also means a domain method cannot return a fact with the ID of another aggregate.

What a handler receives is that fact, not the whole aggregate: the handler of `OrderPlaced` reads the total from the payload and the order from `AggregateID()`.

## Entities

`Entity` is the identity `NewAggregateEvent` wraps a fact with: an ID, which tells one aggregate from another, and a name, which says what kind of aggregate it is, such as `ordering.Order`. Both are fixed by `NewEntity`, with no setter and no exported field; `ID` and `Name` read them.

## Events

There is one event type, `Event[P]`. `NewAggregateEvent` creates the event of an aggregate, and `NewEvent` creates an event that belongs to no aggregate, whose `AggregateName()` and `AggregateID()` are empty:

```go
event, err := ddd.NewEvent(OrderPlaced{Total: 250}, ddd.Metadata{"correlation-id": "request-7"})
if err != nil {
	return err
}

fmt.Println(event.EventName())     // ordering.OrderPlaced
fmt.Println(event.Payload().Total) // 250, with no type assertion
```

The ID of an event is a UUID version 7: its first 48 bits are the instant of creation in milliseconds, so IDs sort by the millisecond of creation, and `OccurredAt()` is that same instant. `Metadata` is the technical context that travels with the event, such as a correlation identifier, kept apart from the payload, and is read and written with `Get`, `Set`, `Del` and `Keys`; the package writes no entry of its own into it. `NewEvent`, `NewAggregateEvent` and `RestoreEvent` copy the metadata they are given and `Metadata()` returns a copy, so the metadata of an event cannot be changed after it is created. The payload is held as given and the event reads its name from it on each call, so a payload held by pointer changes whenever its holder changes it; this is one more reason a payload is a value that carries data only, with an `EventName` that returns a constant.

`Event[P]` is an interface: a store or an adapter may supply its own implementation.

### A payload is plain data

A payload type embeds, at any depth of embedded structs, no value of a kind that can be nil: an interface, a pointer, a map, a slice, a function, a channel or an unsafe pointer. A payload held by pointer is judged by the type it points to. `NewEvent`, `NewAggregateEvent` and `RestoreEvent` refuse any other payload with `ErrOpaquePayload`, after `ErrNilPayload` and before they call `EventName()`, so no method of a refused payload runs. The reason is the method set of a struct: Go counts in it the methods promoted from an embedded field, so a struct that embeds an `EventNamer` interface, or a pointer to a type with an `EventName`, satisfies `EventNamer` even when that field is nil, and calling `EventName()` on it would panic; a struct that embeds a function, map, slice or channel type whose own `EventName` uses the value panics the same way when that value is nil. No constraint can refuse such a type at compile time, and recovering from the panic would hide the mistake, so the type is checked instead. Only embedded fields are looked at, since only they promote methods; a named field of any kind, one that can be nil included, is free: it is data the package never calls. A struct embedded by value is looked at in turn. The check is on the type alone: a payload whose type embeds a value of one of those kinds is refused even when the type declares its own `EventName` and even when the embedded field is not nil.

### Restoring a stored event

`RestoreEvent(payload, record)` rebuilds an event created before from its payload and an `EventRecord`, what a store kept of it: the ID, the aggregate, the metadata and the instant. It creates no ID and reads no clock, and it accepts an ID that is not a UUID version 7, since a store may hold events created elsewhere; a record with no ID or a zero instant is refused with `ErrIncompleteEvent`. A record with a zero `Aggregate` restores an event that belongs to no aggregate. A repository that loads an aggregate gives the payload of each restored event to the aggregate's `Evolve`, which changes the state and decides nothing; `NewEvent` or `NewAggregateEvent` would create a new event, with a new ID and instant, that the next save writes again. The version of an event in its stream is not a field of the event: it belongs to the store, which keeps it beside the row, and the repository of `es` puts it in the metadata of each event it restores, and of each event it saves, under `es.StreamVersionKey`. The example `ExampleRestoreEvent` shows a repository that loads an invoice this way.

## The dispatcher

An `EventDispatcher` delivers the events published on it to the handlers subscribed to it, inside the process, synchronously, in the cycle that published them. It is not a message bus: delivery to other processes belongs to messaging, outside this package.

There is one dispatcher per event type `E`, the sealed interface of the facts of an aggregate: the events `NewAggregateEvent` wraps those facts into are `Event[E]` values, published on an `EventDispatcher[E]`. A handler is subscribed in one of two ways:

- `On` subscribes a function of `Event[P]` and gives it only the events whose payload is a `P`, with the payload already typed. It chooses by the type of the payload, never by the name of the event. `On` accepts a `P` that can be assigned to `E`: a type of payload of `E`, or an interface whose every value is an `E`, which is `E` itself or an interface that embeds `E` and adds methods, as `Refundable` below. The handler receives every event whose payload has type `P` or implements `P`. Every other `P` is refused with `ErrForeignEvent`: a type that is not a payload of `E`, and an interface not every value of which is an `E`, such as `any`, an interface with fewer methods than `E` or one `E` does not implement.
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

The handler subscribed with `On` holds no type switch and no type assertion. `On` returns `ErrForeignEvent` when a `P` cannot be assigned to `E`: a type that is not a payload of `E`, or an interface not every value of which is an `E`; it does so when it is called, which is when the application starts, because Go has no constraint that says one type parameter can be assigned to another.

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

func placeOrder(orders es.AggregateRepository[*Order, OrderEvent], domainEvents ddd.EventPublisher[OrderEvent]) ddd.HandlerFunc[PlaceOrder, string] {
	return func(ctx context.Context, command PlaceOrder) (string, error) {
		order, revision, err := orders.Load(ctx, command.OrderID)
		if err != nil {
			return "", err
		}

		placed, err := order.Place(command.Total)
		if err != nil {
			return "", err
		}

		event, err := orders.Save(ctx, revision, placed)
		if err != nil {
			return "", err
		}

		if err := domainEvents.Publish(ctx, event); err != nil {
			return "", err
		}

		return command.OrderID, nil
	}
}
```

`orders` is the repository of the persistence model `es`, which `ddd.md` does not describe: `Load` returns the order with an `es.Revision[OrderEvent]` and `Save` takes it with the fact, as `es/docs/es.md` explains. The handler decides nothing: the domain method decided, and the handler only carries the fact from the domain to the store and the event from the store to the dispatcher.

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
| Returning the fact of another aggregate from a domain method | Compile time: the fact does not implement the sealed interface. |
| A fact with no state change | Compile time: a fact with no `evolve` does not implement the sealed interface. |
| A payload type with no `EventName()` | Compile time: the type is not an `EventNamer`. |
| A handler of one type subscribed with `Subscribe` to a dispatcher of another | Compile time: the handler is not an `EventHandler` of the dispatcher's type. |
| Reading a payload as the wrong type | Compile time with `On`: the handler receives an `Event[P]` and `Payload()` returns a `P`. A handler subscribed with `Subscribe` receives an `Event[E]`, and reading one payload type out of it is the handler's own type assertion. |
| A handler subscribed with `On` whose payload type cannot be assigned to the event type of the dispatcher: a type that is not one of its payloads, or an interface wider than it | When the application starts: `On` returns `ErrForeignEvent`. |
| A nil handler given to `Subscribe` or `On` | When the application starts: `Subscribe` or `On` returns `ErrNilHandler`. |
| A nil payload or an empty event name | Run time: `ErrNilPayload` or `ErrUnnamedEvent`. |
| A payload whose type embeds a value of a kind that can be nil: an interface, a pointer, a map, a slice, a function, a channel or an unsafe pointer | Run time: `ErrOpaquePayload`, before `EventName()` is called. |
| A record with no ID or a zero instant given to `RestoreEvent` | Run time: `ErrIncompleteEvent`. |
| An `Entity` with no ID or no name given to `NewAggregateEvent` | Run time: `ErrIncompleteEvent`. |
| A nil event or a nil context given to `Publish` | Run time: `ErrNilEvent` or `ErrNilContext`. |
| A specification given a nil rule or a nil violation | Run time: `ErrInvalidSpecification`, when `SatisfiedBy` is called. |

The run-time cases are not caught at compile time because the language cannot express them: whether a value is nil and what a method returns are known only when the program runs, and no constraint can say that a struct embeds no value of a kind that can be nil (see [A payload is plain data](#a-payload-is-plain-data)).

## Errors

Every error the package originates matches one of nine values under `errors.Is`.

| Error | When |
| --- | --- |
| `ErrNilPayload` | `NewEvent`, `NewAggregateEvent` or `RestoreEvent` is given a nil payload: a nil interface, or a nil pointer, map, slice, function or channel held as the payload. Nothing is created or restored. |
| `ErrOpaquePayload` | `NewEvent`, `NewAggregateEvent` or `RestoreEvent` is given a payload whose type, or the type its pointer points to, embeds, at any depth of embedded structs, a value of a kind that can be nil: an interface, a pointer, a map, a slice, a function, a channel or an unsafe pointer. A named field of any kind is free. No method of the payload is called; nothing is created or restored. |
| `ErrUnnamedEvent` | `NewEvent`, `NewAggregateEvent` or `RestoreEvent` is given a payload whose `EventName()` returns the empty string. Nothing is created or restored. |
| `ErrIncompleteEvent` | `RestoreEvent` is given an `EventRecord` whose `ID` is empty or whose `OccurredAt` is the zero time, or `NewAggregateEvent` is given an `Entity` whose ID or name is empty. No event is restored or created. |
| `ErrNilHandler` | `Subscribe` is given a nil handler, or one that holds a nil function, pointer, map, slice or channel; or `On` is given a nil function. Nothing is subscribed. |
| `ErrForeignEvent` | `On` is given a function of `Event[P]` and a dispatcher of `E` to which a `P` cannot be assigned: a type that is not a payload of `E`, or an interface not every value of which is an `E`, such as `any`. Nothing is subscribed. |
| `ErrNilEvent` | `Publish` is given a nil event, or a nil pointer held as an event, anywhere among its events. No handler is called, not even for the events before it. |
| `ErrNilContext` | `Publish` is given a nil context, with or without events. No handler is called. |
| `ErrInvalidSpecification` | `SatisfiedBy` is called on a specification that cannot decide: the zero value, a nil specification, or one built or extended with a nil rule, a nil violation, or a nil pointer held as the violation. No rule is called. |

An error returned by a handler is wrapped with the name of the event, so `errors.Is` and `errors.As` still reach it. The cases in which the package panics are listed in the package documentation.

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

- It holds no aggregate: the aggregate is the product's own struct. It does not save or load one, and it keeps no version of one.
- It does not deliver an event outside the process, retry a delivery or remember what it delivered.
- It does not remove a subscription.
- It opens no transaction and keeps no outbox.
- It defines no command, reply or message type. `Handler[C, R]` takes whatever type the product gives it.
- It has no `Must` variants. A library returns errors.
- It writes no log, metric or trace.
