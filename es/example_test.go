package es_test

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
	"github.com/diurnel/foundation/es/estest"
	"github.com/diurnel/foundation/marshaling"
)

// The domain of the invoice, from here to invoiceState, is written as the
// domain package of a product is: it imports nothing of the foundation.

// invoiceEvent is a fact of an invoice. The unexported evolve seals it,
// and each fact gives itself to the unexported method of the invoice that
// applies it.
type invoiceEvent interface {
	EventName() string
	evolve(i *invoice)
}

// invoiceIssued is the fact that an invoice was issued for an amount.
type invoiceIssued struct {
	Amount int
}

func (invoiceIssued) EventName() string { return "billing.InvoiceIssued" }

func (f invoiceIssued) evolve(i *invoice) { i.issuedWith(f) }

// invoicePaid is the fact that an invoice was paid.
type invoicePaid struct {
	Amount int
}

func (invoicePaid) EventName() string { return "billing.InvoicePaid" }

func (f invoicePaid) evolve(i *invoice) { i.paidWith(f) }

var (
	errAlreadyIssued = errors.New("invoice already issued")
	errNotPayable    = errors.New("invoice not issued or already paid")
)

// invoice is the aggregate of the examples. It has no field of a type of
// the foundation and keeps no version: the version travels in the
// es.Revision that Load returns.
type invoice struct {
	id     string
	amount int
	paid   bool
}

// newInvoice returns an invoice with the given ID and no fact applied, as
// the domain builds it before its first command.
func newInvoice(id string) *invoice {
	return &invoice{id: id}
}

// issue applies and returns the fact that the invoice was issued for
// amount. An invoice already issued is refused.
func (i *invoice) issue(amount int) (invoiceEvent, error) {
	if i.amount != 0 {
		return nil, errAlreadyIssued
	}

	return i.record(invoiceIssued{Amount: amount}), nil
}

// pay applies and returns the fact that the invoice was paid. An invoice
// not issued, or already paid, is refused.
func (i *invoice) pay() (invoiceEvent, error) {
	if i.amount == 0 || i.paid {
		return nil, errNotPayable
	}

	return i.record(invoicePaid{Amount: i.amount}), nil
}

// Evolve applies a fact decided before, such as one the repository
// restored from the stream.
func (i *invoice) Evolve(fact invoiceEvent) { fact.evolve(i) }

// record applies fact and returns it.
func (i *invoice) record(fact invoiceEvent) invoiceEvent {
	fact.evolve(i)

	return fact
}

func (i *invoice) issuedWith(fact invoiceIssued) {
	i.amount = fact.Amount
}

func (i *invoice) paidWith(invoicePaid) {
	i.paid = true
}

// String describes the invoice, as a domain shows it to a person.
func (i *invoice) String() string {
	return fmt.Sprintf("invoice %s of %d, paid: %t", i.id, i.amount, i.paid)
}

// invoiceState is the state of an invoice kept in a snapshot.
type invoiceState struct {
	Amount int
	Paid   bool
}

// invoiceStateOf returns the state of i, for its snapshot.
func invoiceStateOf(i *invoice) invoiceState {
	return invoiceState{Amount: i.amount, Paid: i.paid}
}

// restoreInvoice rebuilds the invoice id from the state of its snapshot.
func restoreInvoice(id string, state invoiceState) *invoice {
	return &invoice{id: id, amount: state.Amount, paid: state.Paid}
}

// invoiceName is the aggregate name of the streams of the invoices.
const invoiceName = "billing.Invoice"

// The slices of the application: one command handler per command, each
// following the command-handler rule of ddd.

// issueInvoice is the command to issue an invoice.
type issueInvoice struct {
	InvoiceID string
	Amount    int
}

// payInvoice is the command to pay an invoice.
type payInvoice struct {
	InvoiceID string
}

// issueInvoiceHandler returns the handler of issueInvoice. The invoice is
// new, and the handler calls Load all the same: the empty stream returns
// the invoice as newInvoice builds it, with a revision at version 0.
func issueInvoiceHandler(invoices es.AggregateRepository[*invoice, invoiceEvent], domainEvents ddd.EventPublisher[invoiceEvent]) ddd.HandlerFunc[issueInvoice, string] {
	return func(ctx context.Context, command issueInvoice) (string, error) {
		billed, revision, err := invoices.Load(ctx, command.InvoiceID)
		if err != nil {
			return "", err
		}

		issued, err := billed.issue(command.Amount)
		if err != nil {
			return "", err
		}

		event, err := invoices.Save(ctx, revision, issued)
		if err != nil {
			return "", err
		}

		return command.InvoiceID, domainEvents.Publish(ctx, event)
	}
}

// payInvoiceHandler returns the handler of payInvoice.
func payInvoiceHandler(invoices es.AggregateRepository[*invoice, invoiceEvent], domainEvents ddd.EventPublisher[invoiceEvent]) ddd.HandlerFunc[payInvoice, string] {
	return func(ctx context.Context, command payInvoice) (string, error) {
		billed, revision, err := invoices.Load(ctx, command.InvoiceID)
		if err != nil {
			return "", err
		}

		paid, err := billed.pay()
		if err != nil {
			return "", err
		}

		event, err := invoices.Save(ctx, revision, paid)
		if err != nil {
			return "", err
		}

		return command.InvoiceID, domainEvents.Publish(ctx, event)
	}
}

// invoiceCodec returns the codec of the facts of an invoice and of its
// snapshot state, encoded as JSON by marshaling.
func invoiceCodec() (*marshaling.Registry, error) {
	codec := marshaling.New()
	json := marshaling.NewJSON()

	_, issuedErr := marshaling.Register[invoiceIssued](codec, invoiceIssued{}.EventName(), json)
	_, paidErr := marshaling.Register[invoicePaid](codec, invoicePaid{}.EventName(), json)
	_, stateErr := marshaling.Register[invoiceState](codec, "billing.InvoiceState", json)

	return codec, errors.Join(issuedErr, paidErr, stateErr)
}

// printStreamVersion is a handler of the events of the invoices that
// prints the name of each event and its version in its stream.
func printStreamVersion(_ context.Context, event ddd.Event[invoiceEvent]) error {
	metadata := event.Metadata()
	fmt.Printf("%s of %s at stream version %v\n", event.EventName(), event.AggregateID(), metadata.Get(es.StreamVersionKey))

	return nil
}

// A command handler loads the aggregate, calls exactly one command method,
// saves its one fact with the revision Load returned and publishes the
// event Save returned. A handler that creates the aggregate calls Load
// too. Of two saves with revisions at the same version, the second returns
// es.ErrConflict.
func Example() {
	ctx := context.Background()

	codec, err := invoiceCodec()
	if err != nil {
		fmt.Println(err)
		return
	}

	invoices, err := es.NewAggregateRepository[*invoice, invoiceEvent](invoiceName, newInvoice, estest.NewEventStore(), codec)
	if err != nil {
		fmt.Println(err)
		return
	}

	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()
	if err = domainEvents.Subscribe(ddd.EventHandlerFunc[invoiceEvent](printStreamVersion)); err != nil {
		fmt.Println(err)
		return
	}

	_, issueErr := issueInvoiceHandler(invoices, domainEvents).Handle(ctx, issueInvoice{InvoiceID: "inv-1", Amount: 120})
	_, payErr := payInvoiceHandler(invoices, domainEvents).Handle(ctx, payInvoice{InvoiceID: "inv-1"})
	fmt.Println(errors.Join(issueErr, payErr))

	fmt.Println(errors.Is(issueTwice(ctx, invoices), es.ErrConflict))

	// Output:
	// billing.InvoiceIssued of inv-1 at stream version 1
	// billing.InvoicePaid of inv-1 at stream version 2
	// <nil>
	// true
}

// issueTwice issues the invoice inv-2 from two loads of its empty stream,
// as two requests that create the same invoice at once do, and returns the
// error of the second save.
func issueTwice(ctx context.Context, invoices es.AggregateRepository[*invoice, invoiceEvent]) error {
	first, r1, err1 := invoices.Load(ctx, "inv-2")
	second, r2, err2 := invoices.Load(ctx, "inv-2")
	if err := errors.Join(err1, err2); err != nil {
		return err
	}

	issued, err := first.issue(80)
	if err != nil {
		return err
	}

	if _, err = invoices.Save(ctx, r1, issued); err != nil {
		return err
	}

	issuedAgain, err := second.issue(80)
	if err != nil {
		return err
	}

	_, err = invoices.Save(ctx, r2, issuedAgain)

	return err
}

// A snapshot is taken as a reaction to a saved and published event: the
// snapshotter subscribed to the dispatcher takes one when its policy is
// satisfied, here every second event, and the next Load starts from it.
func ExampleNewSnapshotter() {
	ctx := context.Background()

	codec, err := invoiceCodec()
	if err != nil {
		fmt.Println(err)
		return
	}

	snapshotStore := estest.NewSnapshotStore()

	invoices, err := snapshottedInvoices(codec, snapshotStore)
	if err != nil {
		fmt.Println(err)
		return
	}

	snapshotter, err := es.NewSnapshotter(invoices, es.EveryEvents[invoiceEvent](2), func(err error) { fmt.Println("no snapshot:", err) })
	if err != nil {
		fmt.Println(err)
		return
	}

	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()
	if err = domainEvents.Subscribe(snapshotter); err != nil {
		fmt.Println(err)
		return
	}

	_, issueErr := issueInvoiceHandler(invoices, domainEvents).Handle(ctx, issueInvoice{InvoiceID: "inv-1", Amount: 120})
	_, payErr := payInvoiceHandler(invoices, domainEvents).Handle(ctx, payInvoice{InvoiceID: "inv-1"})

	kept, found, readErr := snapshotStore.Load(ctx, ddd.NewEntity("inv-1", invoiceName))
	fmt.Println(found, kept.Name, kept.StreamVersion, errors.Join(issueErr, payErr, readErr))

	billed, _, err := invoices.Load(ctx, "inv-1")
	fmt.Println(billed, err)

	// Output:
	// true billing.InvoiceState 2 <nil>
	// restored inv-1 from its snapshot
	// invoice inv-1 of 120, paid: true <nil>
}

// snapshottedInvoices returns the repository of the invoices over a store
// in memory, which starts each Load from the snapshot that snapshotStore
// keeps for the stream.
func snapshottedInvoices(codec es.Codec, snapshotStore es.SnapshotStore) (*es.Repository[*invoice, invoiceEvent], error) {
	restore := func(id string, state invoiceState) *invoice {
		fmt.Println("restored", id, "from its snapshot")

		return restoreInvoice(id, state)
	}

	snapshots, err := es.NewSnapshots("billing.InvoiceState", snapshotStore, codec, invoiceStateOf, restore, 1)
	if err != nil {
		return nil, err
	}

	dropped := func(err error) { fmt.Println("snapshot dropped:", err) }

	return es.NewAggregateRepository[*invoice, invoiceEvent](invoiceName, newInvoice, estest.NewEventStore(), codec, es.WithSnapshots[*invoice, invoiceEvent](snapshots, dropped))
}

// correlationKey is the key of the context value that the examples read
// into the metadata of each event.
type correlationKey struct{}

// correlationOf returns the metadata of an event saved under ctx: the
// correlation ID ctx holds.
func correlationOf(ctx context.Context) ddd.Metadata {
	return ddd.Metadata{"correlation-id": ctx.Value(correlationKey{})}
}

// A StreamReader yields the events of a stream, for a projection or a
// tool that needs the events rather than the aggregate. Each restored
// event holds its version in its stream under es.StreamVersionKey, beside
// what WithMetadata read from the context of its Save.
func ExampleStreamReader_Read() {
	ctx := context.WithValue(context.Background(), correlationKey{}, "request-7")

	codec, err := invoiceCodec()
	if err != nil {
		fmt.Println(err)
		return
	}

	store := estest.NewEventStore()

	invoices, err := es.NewAggregateRepository[*invoice, invoiceEvent](invoiceName, newInvoice, store, codec, es.WithMetadata[*invoice, invoiceEvent](correlationOf))
	if err != nil {
		fmt.Println(err)
		return
	}

	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()
	_, issueErr := issueInvoiceHandler(invoices, domainEvents).Handle(ctx, issueInvoice{InvoiceID: "inv-1", Amount: 120})
	_, payErr := payInvoiceHandler(invoices, domainEvents).Handle(ctx, payInvoice{InvoiceID: "inv-1"})
	fmt.Println(errors.Join(issueErr, payErr))

	reader, err := es.NewStreamReader[invoiceEvent](invoiceName, store, codec)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(printEvents(reader.Read(ctx, "inv-1", 1)))

	// Output:
	// <nil>
	// 1 billing.InvoiceIssued request-7
	// 2 billing.InvoicePaid request-7
	// <nil>
}

// printEvents prints the stream version, the name and the correlation ID
// of each of events, and returns the error that stops them.
func printEvents(events iter.Seq2[ddd.Event[invoiceEvent], error]) error {
	for event, err := range events {
		if err != nil {
			return err
		}

		metadata := event.Metadata()
		fmt.Println(metadata.Get(es.StreamVersionKey), event.EventName(), metadata.Get("correlation-id"))
	}

	return nil
}
