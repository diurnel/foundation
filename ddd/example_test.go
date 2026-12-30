package ddd_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diurnel/foundation/ddd"
)

// The domain of the invoice, from here to invoiceStore, is written as the
// domain package of a product is: it imports nothing of the foundation.

// invoiceEvent is a fact of an invoice. Every fact of the invoice
// implements it, and no other type can: the unexported evolve seals the
// interface. Each fact gives itself to the unexported method of the
// invoice that applies it, so the invoice owns every assignment, and a
// fact with no such method does not compile as an invoiceEvent.
type invoiceEvent interface {
	EventName() string
	evolve(i *invoice)
}

// invoiceIssued is the fact that an invoice was issued for an amount. Like
// every fact, it carries data only: the identity of the invoice belongs to
// the event that wraps it, not to the fact.
type invoiceIssued struct {
	Amount int
}

func (invoiceIssued) EventName() string { return "billing.InvoiceIssued" }

func (f invoiceIssued) evolve(i *invoice) { i.issued(f) }

// invoicePaid is the fact that an invoice was paid.
type invoicePaid struct {
	Amount int
}

func (invoicePaid) EventName() string { return "billing.InvoicePaid" }

func (f invoicePaid) evolve(i *invoice) { i.paidWith(f) }

// invoicePaymentDeclined is the fact that a payment of an invoice was
// declined: a negative outcome the business cares about.
type invoicePaymentDeclined struct {
	Reason string
}

func (invoicePaymentDeclined) EventName() string { return "billing.InvoicePaymentDeclined" }

func (f invoicePaymentDeclined) evolve(i *invoice) { i.paymentDeclined(f) }

// invoiceRefunded is the fact that part of an invoice was refunded.
type invoiceRefunded struct {
	Amount int
}

func (invoiceRefunded) EventName() string { return "billing.InvoiceRefunded" }

func (f invoiceRefunded) evolve(i *invoice) { i.refundedWith(f) }

var (
	errAlreadyIssued  = errors.New("invoice already issued")
	errAlreadyPaid    = errors.New("invoice already paid")
	errRefundTooLarge = errors.New("refund exceeds the amount of the invoice")
	errUnknownInvoice = errors.New("invoice not found")
)

// paymentAttempt is the answer of a payment service to a charge.
type paymentAttempt struct {
	Approved bool
	Reason   string
}

// invoice is an aggregate. It has no field of a type of ddd: a domain
// method validates, applies its fact through record and returns the fact,
// so the invoice holds its new state when the method returns.
type invoice struct {
	id       string
	amount   int
	paid     int
	declines int
	refunded int
}

// newInvoice returns an invoice with the given ID and no fact applied, as
// a repository creates one before its first domain method is called.
func newInvoice(id string) *invoice {
	return &invoice{id: id}
}

// issue is a domain method: it validates, applies the fact that the
// invoice was issued and returns it.
func (i *invoice) issue(amount int) (invoiceEvent, error) {
	if i.amount != 0 {
		return nil, errAlreadyIssued
	}

	return i.record(invoiceIssued{Amount: amount}), nil
}

// pay is a domain method: it applies and returns the one fact the attempt
// leads to. A declined attempt is a fact; paying an invoice already paid
// is refused, and nothing is applied.
func (i *invoice) pay(attempt paymentAttempt) (invoiceEvent, error) {
	if i.outstanding() == 0 {
		return nil, errAlreadyPaid
	}

	if !attempt.Approved {
		return i.record(invoicePaymentDeclined{Reason: attempt.Reason}), nil
	}

	return i.record(invoicePaid{Amount: i.outstanding()}), nil
}

// refund is a domain method: it validates, applies the fact of the refund
// and returns it.
func (i *invoice) refund(amount int) (invoiceEvent, error) {
	if i.refunded+amount > i.amount {
		return nil, errRefundTooLarge
	}

	return i.record(invoiceRefunded{Amount: amount}), nil
}

// Evolve applies a fact that was decided before, such as one a repository
// restored from its store. It validates nothing and decides nothing.
func (i *invoice) Evolve(fact invoiceEvent) { fact.evolve(i) }

// record applies fact to the invoice and returns it, for the domain
// method that decided it to return.
func (i *invoice) record(fact invoiceEvent) invoiceEvent {
	fact.evolve(i)

	return fact
}

// outstanding returns what is left to pay.
func (i *invoice) outstanding() int { return i.amount - i.paid }

func (i *invoice) issued(fact invoiceIssued) { i.amount = fact.Amount }

func (i *invoice) paidWith(fact invoicePaid) { i.paid += fact.Amount }

func (i *invoice) paymentDeclined(invoicePaymentDeclined) { i.declines++ }

func (i *invoice) refundedWith(fact invoiceRefunded) { i.refunded += fact.Amount }

// invoiceName is the name of the aggregate in the events of an invoice.
const invoiceName = "billing.Invoice"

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

// save keeps the invoice and returns the event of the fact it saved: the
// fact wrapped into an event of the invoice, as a repository does.
func (s invoiceStore) save(_ context.Context, saved *invoice, fact invoiceEvent) (ddd.Event[invoiceEvent], error) {
	event, err := ddd.NewAggregateEvent(ddd.NewEntity(saved.id, invoiceName), fact)
	if err != nil {
		return nil, err
	}

	s[saved.id] = saved

	return event, nil
}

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
// invoice, calls the domain method, saves the fact the method returned and
// publishes on domainEvents the event the save returned.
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

		event, err := invoices.save(ctx, loaded, paid)
		if err != nil {
			return receipt{}, err
		}

		if err := domainEvents.Publish(ctx, event); err != nil {
			return receipt{}, err
		}

		return receipt{InvoiceID: command.InvoiceID, Outstanding: loaded.outstanding()}, nil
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

// An accepted command: the domain method applies its fact and returns it,
// and the repository wraps the fact into an event of the invoice when it
// saves it. The invoice already holds its new state.
func ExampleNewAggregateEvent() {
	billed := newInvoice("INV-1")
	if _, err := billed.issue(250); err != nil {
		fmt.Println(err)
		return
	}

	paid, err := billed.pay(paymentAttempt{Approved: true})
	if err != nil {
		fmt.Println(err)
		return
	}

	event, err := ddd.NewAggregateEvent(ddd.NewEntity("INV-1", invoiceName), paid)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(event.EventName(), event.AggregateName(), event.AggregateID())
	fmt.Printf("%+v\n", event.Payload())
	fmt.Println(billed.paid, billed.outstanding())

	// Output:
	// billing.InvoicePaid billing.Invoice INV-1
	// {Amount:250}
	// 250 0
}

// A rejected command: the domain method returns an error and no fact, and
// applies nothing, so there is nothing to wrap.
func ExampleNewAggregateEvent_rejected() {
	billed := newInvoice("INV-1")
	if _, err := billed.issue(250); err != nil {
		fmt.Println(err)
		return
	}
	if _, err := billed.pay(paymentAttempt{Approved: true}); err != nil {
		fmt.Println(err)
		return
	}

	again, err := billed.pay(paymentAttempt{Approved: true})

	fmt.Println(again == nil)
	fmt.Println(errors.Is(err, errAlreadyPaid))
	fmt.Println(billed.paid)

	// Output:
	// true
	// true
	// 250
}

// A negative outcome: a rejected command returns an error, while a
// negative outcome the business cares about, such as a declined payment,
// is a fact, applied, returned and wrapped like any other.
func ExampleNewAggregateEvent_negativeOutcome() {
	billed := newInvoice("INV-1")
	if _, err := billed.issue(250); err != nil {
		fmt.Println(err)
		return
	}

	declined, err := billed.pay(paymentAttempt{Approved: false, Reason: "card expired"})
	if err != nil {
		fmt.Println(err)
		return
	}

	event, err := ddd.NewAggregateEvent(ddd.NewEntity("INV-1", invoiceName), declined)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(event.EventName(), event.AggregateID())
	fmt.Printf("%+v\n", event.Payload())
	fmt.Println(billed.declines, billed.outstanding())

	// Output:
	// billing.InvoicePaymentDeclined INV-1
	// {Reason:card expired}
	// 1 250
}

// invoiceRow is what a store kept of an event of an invoice.
type invoiceRow struct {
	ID         string
	Payload    invoiceEvent
	OccurredAt time.Time
}

// A repository loads an invoice: it restores each stored event of the
// invoice and gives its payload to Evolve, which applies the fact and
// decides nothing, so no domain method runs again.
func ExampleRestoreEvent() {
	issuedAt := time.Date(2026, time.March, 4, 10, 0, 0, 0, time.UTC)
	paidAt := issuedAt.Add(24 * time.Hour)

	rows := []invoiceRow{
		{ID: "evt-1", Payload: invoiceIssued{Amount: 250}, OccurredAt: issuedAt},
		{ID: "evt-2", Payload: invoicePaid{Amount: 250}, OccurredAt: paidAt},
	}

	loaded := newInvoice("INV-1")

	for _, row := range rows {
		event, err := ddd.RestoreEvent(row.Payload, ddd.EventRecord{
			ID:         row.ID,
			Aggregate:  ddd.NewEntity(loaded.id, invoiceName),
			OccurredAt: row.OccurredAt,
		})
		if err != nil {
			fmt.Println(err)
			return
		}

		loaded.Evolve(event.Payload())
	}

	fmt.Println(loaded.amount, loaded.paid, loaded.outstanding())

	// Output:
	// 250 250 0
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

// A domain method returns its fact, the fact is wrapped into an event of
// the invoice and published, and a handler subscribed with On receives it
// with its payload already typed.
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

	billed := newInvoice("INV-1")
	if _, err = billed.issue(250); err != nil {
		fmt.Println(err)
		return
	}

	refunded, err := billed.refund(100)
	if err != nil {
		fmt.Println(err)
		return
	}

	event, err := ddd.NewAggregateEvent(ddd.NewEntity("INV-1", invoiceName), refunded)
	if err != nil {
		fmt.Println(err)
		return
	}

	err = domainEvents.Publish(context.Background(), event)
	fmt.Println(err)

	// Output:
	// refund 100 to the payer of billing.Invoice INV-1
	// <nil>
}

// A dispatcher delivers each event to the handlers subscribed to it, in the
// order of subscription. A handler subscribed with names receives only the
// events with those names. The events of two facts are published with one
// call.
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

	billed := newInvoice("INV-1")
	issued, err := billed.issue(250)
	if err != nil {
		fmt.Println(err)
		return
	}
	paid, err := billed.pay(paymentAttempt{Approved: true})
	if err != nil {
		fmt.Println(err)
		return
	}

	entity := ddd.NewEntity("INV-1", invoiceName)
	issuedEvent, err := ddd.NewAggregateEvent(entity, issued)
	if err != nil {
		fmt.Println(err)
		return
	}
	paidEvent, err := ddd.NewAggregateEvent(entity, paid)
	if err != nil {
		fmt.Println(err)
		return
	}

	err = domainEvents.Publish(context.Background(), issuedEvent, paidEvent)
	fmt.Println(err)

	// Output:
	// ledger received billing.InvoiceIssued for INV-1
	// mailer received billing.InvoiceIssued for INV-1
	// ledger received billing.InvoicePaid for INV-1
	// <nil>
}

// A command handler has the one shape of every slice and view handler: it
// takes a command and returns a result. This one loads the invoice, calls
// the domain method, saves the fact the method returned and publishes the
// event the save returned.
func ExampleHandlerFunc() {
	billed := newInvoice("INV-7")
	if _, err := billed.issue(400); err != nil {
		fmt.Println(err)
		return
	}

	invoices := invoiceStore{billed.id: billed}

	domainEvents := ddd.NewEventDispatcher[invoiceEvent]()

	err := ddd.On(domainEvents, func(_ context.Context, event ddd.Event[invoicePaid]) error {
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
