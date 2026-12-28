// Package ddd provides the building blocks of a domain model: entities,
// aggregates typed by the events they record, one event type, the state
// changes through which an aggregate applies its events, an in-process
// dispatcher, one shape for handlers, and specifications composed from
// business rules. It imports only the Go standard library.
//
// # The typed path
//
// An [Aggregate] of E records only a payload that implements E. E is a
// sealed interface of the product: it embeds [EventNamer] and adds an
// unexported method, so the payload of another aggregate fails to compile
// as an argument of Record. A payload carries data only, and the name of
// its event comes from its EventName method.
//
//	type OrderEvent interface {
//		ddd.EventNamer
//		orderEvent()
//	}
//
// # The aggregate rule
//
// A domain method validates, records exactly one event with
// Record(aggregate, payload) and returns it. It assigns no field: the state
// changes only when the event is applied, through a [StateChanges] table
// that holds one unexported method of the aggregate for each payload type,
// with no type switch. [Aggregate.Record] applies the event before it
// keeps it.
//
//	var orderStateChanges = ddd.NewStateChanges[OrderEvent](
//		ddd.Apply((*Order).placed),
//	)
//
//	func (o *Order) ApplyEvent(event ddd.Event[OrderEvent]) error {
//		return orderStateChanges.Apply(o, event)
//	}
//
//	func (o *Order) Place(total int) (ddd.Event[OrderEvent], error) {
//		if total <= 0 {
//			return nil, ErrEmptyOrder
//		}
//
//		return o.Record(o, OrderPlaced{Total: total})
//	}
//
// # The command-handler rule
//
// A command handler loads the aggregate, calls the domain method, saves
// the aggregate and publishes the event the domain method returned on an
// [EventDispatcher] of E. It never reads or commits the events the
// aggregate recorded.
//
//	order, err := orders.Load(ctx, command.OrderID)
//	if err != nil {
//		return err
//	}
//
//	placed, err := order.Place(command.Total)
//	if err != nil {
//		return err
//	}
//
//	if err := orders.Save(ctx, order); err != nil {
//		return err
//	}
//
//	return domainEvents.Publish(ctx, placed)
//
// # Where a mistake fails
//
// At compile time: a payload of another aggregate given to Record, a value
// with no ApplyEvent given as its [EventApplier], a payload type with no
// EventName, an event of another event type given to [StateChanges.Apply],
// and a handler of one type given to Subscribe of a dispatcher of another.
//
// When the application starts: a handler given to [On] whose payload type
// does not belong to the dispatcher.
//
// At run time, because whether a value is nil or what a method returns is
// known only when the program runs, and Go has no constraint that says one
// type parameter can be assigned to another: a nil payload, an empty event
// name, a nil applier, a payload the table has no state change for or two
// state changes for, a table that holds a nil state change, an incomplete
// event record, a nil event, a nil context, and an invalid specification.
//
// # Errors
//
// Every error the package originates matches one of these, under [errors.Is]:
//
//   - [ErrNilPayload]: a nil payload, or a nil event given to the table.
//   - [ErrUnnamedEvent]: a payload whose EventName is empty.
//   - [ErrIncompleteEvent]: a record with no ID or no instant given to
//     [RestoreEvent].
//   - [ErrNilApplier]: a nil [EventApplier] given to Record.
//   - [ErrUnappliedEvent]: a payload no entry of the table accepts.
//   - [ErrAmbiguousStateChange]: a payload two entries of the table accept.
//   - [ErrNilStateChange]: a table that holds a nil state change.
//   - [ErrNilHandler]: a nil handler given to Subscribe or to On.
//   - [ErrForeignEvent]: a handler given to On for a foreign payload type.
//   - [ErrNilEvent]: a nil event given to Publish.
//   - [ErrNilContext]: a nil context given to Publish.
//   - [ErrInvalidSpecification]: a specification that cannot decide.
//
// # Panics
//
// The package returns an error for invalid input and does not panic, with
// these exceptions: [Metadata.Set] on a nil Metadata, as a write to any
// nil map; a method called on a nil *[EventDispatcher] or a nil
// *[Aggregate], and [On] given a nil dispatcher, as any nil pointer
// dereference. A nil aggregate given to [StateChanges.Apply] is passed on
// to the state change as it is.
//
// The reasons for these choices and the details are in docs/ddd.md.
package ddd
