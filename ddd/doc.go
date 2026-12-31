// Package ddd provides the building blocks a domain model is used through:
// one event type that wraps the fact of an aggregate, an in-process
// dispatcher, one shape for handlers, and specifications composed from
// business rules. It imports only the Go standard library.
//
// # The domain imports nothing of the foundation
//
// The domain package of a product declares its aggregates and their facts
// in plain Go. The facts of an aggregate share a sealed interface whose
// unexported evolve gives the fact to the unexported method of the
// aggregate that applies it, so the aggregate owns every assignment and a
// fact with no such method does not compile. A domain method validates,
// applies its fact through a local record and returns the fact:
//
//	type OrderEvent interface {
//		EventName() string
//		evolve(o *Order)
//	}
//
//	func (p OrderPlaced) evolve(o *Order) { o.placedWith(p) }
//
//	func (o *Order) Place(total int) (OrderEvent, error) {
//		if total <= 0 {
//			return nil, ErrEmptyOrder
//		}
//
//		return o.record(OrderPlaced{Total: total}), nil
//	}
//
//	func (o *Order) record(fact OrderEvent) OrderEvent {
//		fact.evolve(o)
//
//		return fact
//	}
//
// An exported Evolve applies a fact that was decided before, for the
// repository that loads the aggregate.
//
// # The typed path
//
// A fact is an [EventNamer]: its EventName gives the name of the event. A
// repository that saves a fact wraps it with [NewAggregateEvent] into an
// [Event] of the sealed interface E, carrying the name and the ID of the
// aggregate. The event is published on an [EventDispatcher] of E, and a
// handler subscribed with [On] receives it with its payload already typed.
// [RestoreEvent] rebuilds a stored event, whose payload the repository
// gives to Evolve.
//
// # The command-handler rule
//
// A command handler creates or loads the aggregate, calls the domain
// method, saves the fact the method returned and publishes the event the
// save returned. It decides nothing itself. With the repository of the
// persistence model es, Load also returns the revision of the aggregate,
// which Save takes.
//
//	order, revision, err := orders.Load(ctx, command.OrderID)
//	if err != nil {
//		return err
//	}
//
//	placed, err := order.Place(command.Total)
//	if err != nil {
//		return err
//	}
//
//	event, err := orders.Save(ctx, revision, placed)
//	if err != nil {
//		return err
//	}
//
//	return domainEvents.Publish(ctx, event)
//
// # Errors
//
// Every error the package originates matches one of these, under [errors.Is]:
//
//   - [ErrNilPayload]: a nil payload.
//   - [ErrOpaquePayload]: a payload whose type, or the type its pointer
//     points to, embeds, at any depth of embedded structs, a value of a
//     kind that can be nil: an interface, a pointer, a map, a slice, a
//     function, a channel or an unsafe pointer. A named field of any kind
//     is free.
//   - [ErrUnnamedEvent]: a payload whose EventName is empty.
//   - [ErrIncompleteEvent]: a record with no ID or no instant given to
//     [RestoreEvent], or an entity with no ID or no name given to
//     [NewAggregateEvent].
//   - [ErrNilHandler]: a nil handler given to Subscribe or to On.
//   - [ErrForeignEvent]: a handler given to On for a payload type that
//     cannot be assigned to the event type of the dispatcher: a type that
//     is not a payload of it, or an interface wider than it, such as any.
//   - [ErrNilEvent]: a nil event given to Publish.
//   - [ErrNilContext]: a nil context given to Publish.
//   - [ErrInvalidSpecification]: a specification that cannot decide.
//
// # Panics
//
// The package returns an error for invalid input and does not panic, with
// these exceptions: [Metadata.Set] on a nil Metadata, as a write to any
// nil map; a method called on a nil *[EventDispatcher], and [On] given a
// nil dispatcher, as any nil pointer dereference.
//
// The reasons for these choices, where each mistake fails, at compile time,
// when the application starts or at run time, and the details are in
// docs/ddd.md.
package ddd
