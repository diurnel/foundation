package ddd_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diurnel/foundation/ddd"
)

// invoiceEvent is what an invoice records. Every payload of an event of
// the invoice implements it, and no other type can: the unexported method
// seals the interface, so the payload of another aggregate does not compile
// as an argument of Record.
type invoiceEvent interface {
	ddd.EventNamer
	// invoiceEvent marks a payload as an event of the invoice.
	invoiceEvent()
}

// invoiceIssued is the fact that an invoice was issued for an amount. Like
// every payload, it carries data only: the identity of the invoice is a
// field of the event, not of the payload.
type invoiceIssued struct {
	Amount int
}

func (invoiceIssued) EventName() string { return "billing.InvoiceIssued" }

func (invoiceIssued) invoiceEvent() {}

// invoicePaid is the fact that an invoice was paid.
type invoicePaid struct {
	Amount int
}

func (invoicePaid) EventName() string { return "billing.InvoicePaid" }

func (invoicePaid) invoiceEvent() {}

// invoicePaymentDeclined is the fact that a payment of an invoice was
// declined: a negative outcome the business cares about.
type invoicePaymentDeclined struct {
	Reason string
}

func (invoicePaymentDeclined) EventName() string { return "billing.InvoicePaymentDeclined" }

func (invoicePaymentDeclined) invoiceEvent() {}

// invoiceRefunded is the fact that part of an invoice was refunded.
type invoiceRefunded struct {
	Amount int
}

func (invoiceRefunded) EventName() string { return "billing.InvoiceRefunded" }

func (invoiceRefunded) invoiceEvent() {}

// invoiceVoided is an event of the invoice that the table of state changes
// has no entry for, as a payload is when its state change was forgotten.
type invoiceVoided struct{}

func (invoiceVoided) EventName() string { return "billing.InvoiceVoided" }

func (invoiceVoided) invoiceEvent() {}

var (
	errAlreadyPaid    = errors.New("invoice already paid")
	errRefundTooLarge = errors.New("refund exceeds the amount of the invoice")
	errUnknownInvoice = errors.New("invoice not found")
)

// paymentAttempt is the answer of a payment provider to a charge.
type paymentAttempt struct {
	Approved bool
	Reason   string
}

// invoice is an aggregate: it embeds [ddd.Aggregate] by value, is used
// through a pointer and changes its state only through its table of state
// changes.
type invoice struct {
	ddd.Aggregate[invoiceEvent]

	amount   int
	paid     int
	declines int
	refunded int
}

// invoiceStateChanges is the table through which an invoice changes its
// state: one unexported method of the invoice for each payload type.
var invoiceStateChanges = ddd.NewStateChanges[invoiceEvent](
	ddd.Apply((*invoice).issued),
	ddd.Apply((*invoice).paidWith),
	ddd.Apply((*invoice).paymentDeclined),
	ddd.Apply((*invoice).refundedWith),
)

// issueInvoice is a factory: it returns a new invoice and the event of its
// issue, for the command handler that called it to publish.
func issueInvoice(id string, amount int) (*invoice, ddd.Event[invoiceEvent], error) {
	created := &invoice{Aggregate: ddd.NewAggregate[invoiceEvent](id, "billing.Invoice")}

	event, err := created.Record(created, invoiceIssued{Amount: amount})
	if err != nil {
		return nil, nil, err
	}

	return created, event, nil
}

// ApplyEvent changes the state of the invoice from event, through its
// table of state changes.
func (i *invoice) ApplyEvent(event ddd.Event[invoiceEvent]) error {
	return invoiceStateChanges.Apply(i, event)
}

// pay is a domain method: it validates, records the one event the attempt
// leads to and returns it. A declined attempt is a fact and is recorded;
// paying an invoice already paid is refused and records nothing.
func (i *invoice) pay(attempt paymentAttempt) (ddd.Event[invoiceEvent], error) {
	if i.outstanding() == 0 {
		return nil, errAlreadyPaid
	}

	if !attempt.Approved {
		return i.Record(i, invoicePaymentDeclined{Reason: attempt.Reason})
	}

	return i.Record(i, invoicePaid{Amount: i.outstanding()})
}

// refund is a domain method: it validates and returns the event Record
// returned, for the command handler that called it to publish.
func (i *invoice) refund(amount int) (ddd.Event[invoiceEvent], error) {
	if i.refunded+amount > i.amount {
		return nil, errRefundTooLarge
	}

	return i.Record(i, invoiceRefunded{Amount: amount})
}

// outstanding returns what is left to pay.
func (i *invoice) outstanding() int { return i.amount - i.paid }

func (i *invoice) issued(event invoiceIssued) { i.amount = event.Amount }

func (i *invoice) paidWith(event invoicePaid) { i.paid += event.Amount }

func (i *invoice) paymentDeclined(invoicePaymentDeclined) { i.declines++ }

func (i *invoice) refundedWith(event invoiceRefunded) { i.refunded += event.Amount }

// invoiceStore keeps invoices in memory, in place of the repository of a
// product.
type invoiceStore map[string]*invoice

// load returns the invoice with the given ID.
func (s invoiceStore) load(id string) (*invoice, error) {
	loaded, ok := s[id]
	if !ok {
		return nil, errUnknownInvoice
	}

	return loaded, nil
}

// save keeps the invoice.
func (s invoiceStore) save(saved *invoice) { s[saved.ID()] = saved }

// payInvoice is the command to pay an invoice.
type payInvoice struct {
	InvoiceID string
	Attempt   paymentAttempt
}

// receipt is the result of paying an invoice.
type receipt struct {
	InvoiceID   string
	Outstanding int
}

// payInvoiceHandler returns the handler of payInvoice. It loads the
// invoice, calls the domain method, saves the invoice and publishes on
// domainEvents the event the domain method returned.
func payInvoiceHandler(invoices invoiceStore, domainEvents ddd.EventPublisher[invoiceEvent]) ddd.HandlerFunc[payInvoice, receipt] {
	return func(ctx context.Context, command payInvoice) (receipt, error) {
		loaded, err := invoices.load(command.InvoiceID)
		if err != nil {
			return receipt{}, err
		}

		paid, err := loaded.pay(command.Attempt)
		if err != nil {
			return receipt{}, err
		}

		invoices.save(loaded)

		if err := domainEvents.Publish(ctx, paid); err != nil {
			return receipt{}, err
		}

		return receipt{InvoiceID: loaded.ID(), Outstanding: loaded.outstanding()}, nil
	}
}

type applicant struct {
	Email           string
	Age             int
	GuardianConsent bool
}

var (
	errEmailRequired = errors.New("email is required")
	errMinor         = errors.New("must be at least 18")
)

func hasEmail(a applicant) error {
	if a.Email == "" {
		return errEmailRequired
	}

	return nil
}

func isAdult(a applicant) error {
	if a.Age < 18 {
		return errMinor
	}

	return nil
}

func hasGuardianConsent(a applicant) error {
	if !a.GuardianConsent {
		return errors.New("no guardian consent")
	}

	return nil
}

// Record applies the event through the table of state changes before it
// keeps it, so the state the state change set is there when Record
// returns. A payload the table has no entry for is refused.
func ExampleStateChanges() {
	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(issued.amount)

	voided, err := ddd.NewEvent[invoiceEvent](invoiceVoided{})
	if err != nil {
		fmt.Println(err)
		return
	}

	err = invoiceStateChanges.Apply(issued, voided)
	fmt.Println(errors.Is(err, ddd.ErrUnappliedEvent))

	// Output:
	// 250
	// true
}

// An accepted command: the domain method records the event and returns
// it, named by its payload and carrying the ID of the invoice.
func ExampleAggregate_Record() {
	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	paid, err := issued.pay(paymentAttempt{Approved: true})
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(paid.EventName(), paid.AggregateID())
	fmt.Printf("%+v %v\n", paid.Payload(), err)

	// Output:
	// billing.InvoicePaid INV-1
	// {Amount:250} <nil>
}

// A rejected command: the domain method returns an error and no event, and
// never calls Record, so nothing more is recorded or applied.
func ExampleAggregate_Record_rejected() {
	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	if _, err = issued.pay(paymentAttempt{Approved: true}); err != nil {
		fmt.Println(err)
		return
	}

	again, err := issued.pay(paymentAttempt{Approved: true})

	fmt.Println(again == nil)
	fmt.Println(errors.Is(err, errAlreadyPaid))
	fmt.Println(issued.paid)

	// Output:
	// true
	// true
	// 250
}

// A negative outcome: a rejected command returns an error, while a
// negative outcome the business cares about, such as a declined payment,
// is a fact and is recorded as an event like any other.
func ExampleAggregate_Record_negativeOutcome() {
	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	declined, err := issued.pay(paymentAttempt{Approved: false, Reason: "card expired"})
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(declined.EventName())
	fmt.Printf("%+v %v\n", declined.Payload(), err)

	// Output:
	// billing.InvoicePaymentDeclined
	// {Reason:card expired} <nil>
}

// This is what the code that saves an aggregate does, outside this
// package: it reads the uncommitted events, saves them, and commits them
// once the save succeeded. A command handler never calls these two
// methods: it publishes the event the domain method returned.
func ExampleAggregate_CommitEvents() {
	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	if _, err = issued.pay(paymentAttempt{Approved: true}); err != nil {
		fmt.Println(err)
		return
	}

	for _, event := range issued.UncommittedEvents() {
		fmt.Printf("%s of %s %s: %+v\n", event.EventName(), event.AggregateName(), event.AggregateID(), event.Payload())
	}

	issued.CommitEvents()
	fmt.Println(len(issued.UncommittedEvents()))

	// Output:
	// billing.InvoiceIssued of billing.Invoice INV-1: {Amount:250}
	// billing.InvoicePaid of billing.Invoice INV-1: {Amount:250}
	// 0
}

// invoiceRow is what a store kept of an event of an invoice.
type invoiceRow struct {
	ID         string
	Payload    invoiceEvent
	OccurredAt time.Time
}

// A repository loads an invoice: it restores each stored event of the
// invoice and gives it to ApplyEvent, which changes the state and records
// nothing, so the loaded invoice has no uncommitted event.
func ExampleRestoreEvent() {
	issuedAt := time.Date(2026, time.March, 4, 10, 0, 0, 0, time.UTC)
	paidAt := issuedAt.Add(24 * time.Hour)

	rows := []invoiceRow{
		{ID: "evt-1", Payload: invoiceIssued{Amount: 250}, OccurredAt: issuedAt},
		{ID: "evt-2", Payload: invoicePaid{Amount: 250}, OccurredAt: paidAt},
	}

	loaded := &invoice{Aggregate: ddd.NewAggregate[invoiceEvent]("INV-1", "billing.Invoice")}

	for _, row := range rows {
		event, err := ddd.RestoreEvent(row.Payload, ddd.EventRecord{
			ID:         row.ID,
			Aggregate:  ddd.NewEntity(loaded.ID(), loaded.Name()),
			OccurredAt: row.OccurredAt,
		})
		if err != nil {
			fmt.Println(err)
			return
		}

		if err := loaded.ApplyEvent(event); err != nil {
			fmt.Println(err)
			return
		}
	}

	fmt.Println(loaded.amount, loaded.paid, loaded.outstanding())
	fmt.Println(len(loaded.UncommittedEvents()))

	// Output:
	// 250 250 0
	// 0
}

// An event takes its name from its payload. The payload is typed and read
// with no type assertion, and the metadata is kept apart from it.
func ExampleNewEvent() {
	event, err := ddd.NewEvent(
		invoiceIssued{Amount: 250},
		ddd.Metadata{"correlation-id": "request-7"},
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(event.EventName())
	fmt.Println(event.Payload().Amount)
	fmt.Println(event.Metadata().Get("correlation-id"))

	// Output:
	// billing.InvoiceIssued
	// 250
	// request-7
}

// A domain method returns the event it recorded, the caller publishes that
// event, and a handler subscribed with On receives it with its payload
// already typed. Nothing here reads or commits the uncommitted events of
// the aggregate: that belongs to the code that saves it.
func ExampleOn() {
	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()

	err := ddd.On(domainEvents, func(_ context.Context, event ddd.Event[invoiceRefunded]) error {
		fmt.Printf("refund %d to the payer of %s %s\n", event.Payload().Amount, event.AggregateName(), event.AggregateID())
		return nil
	})
	if err != nil {
		fmt.Println(err)
		return
	}

	issued, _, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}

	refunded, err := issued.refund(100)
	if err != nil {
		fmt.Println(err)
		return
	}

	err = domainEvents.Publish(context.Background(), refunded)
	fmt.Println(err)

	// Output:
	// refund 100 to the payer of billing.Invoice INV-1
	// <nil>
}

// A dispatcher delivers each event to the handlers subscribed to it, in the
// order of subscription. A handler subscribed with names receives only the
// events with those names. The events the factory and the domain method
// returned are published with one call.
func ExampleEventDispatcher() {
	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()

	ledger := ddd.EventHandlerFunc[invoiceEvent](func(_ context.Context, event ddd.Event[invoiceEvent]) error {
		fmt.Printf("ledger received %s for %s\n", event.EventName(), event.AggregateID())
		return nil
	})
	mailer := ddd.EventHandlerFunc[invoiceEvent](func(_ context.Context, event ddd.Event[invoiceEvent]) error {
		fmt.Printf("mailer received %s for %s\n", event.EventName(), event.AggregateID())
		return nil
	})

	if err := domainEvents.Subscribe(ledger); err != nil {
		fmt.Println(err)
		return
	}
	if err := domainEvents.Subscribe(mailer, "billing.InvoiceIssued"); err != nil {
		fmt.Println(err)
		return
	}

	issued, created, err := issueInvoice("INV-1", 250)
	if err != nil {
		fmt.Println(err)
		return
	}
	paid, err := issued.pay(paymentAttempt{Approved: true})
	if err != nil {
		fmt.Println(err)
		return
	}

	err = domainEvents.Publish(context.Background(), created, paid)
	fmt.Println(err)

	// Output:
	// ledger received billing.InvoiceIssued for INV-1
	// mailer received billing.InvoiceIssued for INV-1
	// ledger received billing.InvoicePaid for INV-1
	// <nil>
}

// A command handler has the one shape of every slice and view handler: it
// takes a command and returns a result. This one loads the invoice, calls
// the domain method, saves the invoice and publishes the event the domain
// method returned.
func ExampleHandlerFunc() {
	issued, _, err := issueInvoice("INV-7", 400)
	if err != nil {
		fmt.Println(err)
		return
	}

	invoices := invoiceStore{}
	invoices.save(issued)

	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()

	err = ddd.On(domainEvents, func(_ context.Context, event ddd.Event[invoicePaid]) error {
		fmt.Printf("send a receipt of %d for %s\n", event.Payload().Amount, event.AggregateID())
		return nil
	})
	if err != nil {
		fmt.Println(err)
		return
	}

	var handler ddd.Handler[payInvoice, receipt] = payInvoiceHandler(invoices, domainEvents)

	result, err := handler.Handle(context.Background(), payInvoice{
		InvoiceID: "INV-7",
		Attempt:   paymentAttempt{Approved: true},
	})
	fmt.Printf("%+v %v\n", result, err)

	// Output:
	// send a receipt of 400 for INV-7
	// {InvoiceID:INV-7 Outstanding:0} <nil>
}

// A specification built with NewSpecification applies every rule and
// reports every violation, one per line.
func ExampleSpecification() {
	spec := ddd.NewSpecification(hasEmail).And(isAdult)

	fmt.Println(spec.SatisfiedBy(applicant{Email: "ada@example.com", Age: 30}))
	fmt.Println(spec.SatisfiedBy(applicant{Email: "", Age: 12}))

	// Output:
	// <nil>
	// email is required
	// must be at least 18
}

// Unless pardons what failed before it: a minor with the consent of a
// guardian passes the age rule. It has no effect on the rules added after
// it, so the same minor without an email still fails.
func ExampleSpecification_Unless() {
	spec := ddd.NewSpecification(isAdult).Unless(hasGuardianConsent).And(hasEmail)

	fmt.Println(spec.SatisfiedBy(applicant{Email: "ada@example.com", Age: 12}))
	fmt.Println(spec.SatisfiedBy(applicant{Email: "ada@example.com", Age: 12, GuardianConsent: true}))
	fmt.Println(spec.SatisfiedBy(applicant{Age: 12, GuardianConsent: true}))

	// Output:
	// must be at least 18
	// <nil>
	// email is required
}

// A first-failure specification reports the first violation alone, as the
// error the rule returned, and calls no later rule once one failed.
func ExampleNewFirstFailureSpecification() {
	spec := ddd.NewFirstFailureSpecification(hasEmail).And(isAdult)

	err := spec.SatisfiedBy(applicant{Email: "", Age: 12})

	fmt.Println(err)
	fmt.Println(errors.Is(err, errEmailRequired), errors.Is(err, errMinor))

	// Output:
	// email is required
	// true false
}
