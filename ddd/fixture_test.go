package ddd_test

import (
	"errors"
	"testing"

	"github.com/diurnel/foundation/ddd"
)

const (
	orderID       = "order-42"
	orderName     = "ordering.Order"
	correlationID = "correlation-id"
)

// The names of the events the tests of this package create.
const (
	orderPlacedName    = "ordering.OrderPlaced"
	orderCancelledName = "ordering.OrderCancelled"
	orderShippedName   = "ordering.OrderShipped"
)

var (
	errAlreadyPlaced = errors.New("order already placed")
	errNotPlaced     = errors.New("order not placed")
)

// order is the aggregate of these tests, written as a product writes one:
// it has no field of a type of ddd, a domain method applies its fact
// through record and returns it, and each fact changes the state through
// an unexported method of the order.
type order struct {
	id       string
	placed   bool
	total    int
	reason   string
	tracking string
	refusal  string
	notices  []string
}

// orderEvent is a fact of the order: the payload type of the events of the
// order and of the dispatcher they are published on. The unexported evolve
// seals it, and each fact gives itself to the unexported method of the
// order that applies it.
type orderEvent interface {
	EventName() string
	evolve(o *order)
}

// newOrder returns an order with the given ID and no fact applied.
func newOrder(id string) *order {
	return &order{id: id}
}

// place applies and returns the fact that the order was placed for the
// given total. An order already placed is refused.
func (o *order) place(total int) (orderEvent, error) {
	if o.placed {
		return nil, errAlreadyPlaced
	}

	return o.record(orderPlaced{Total: total}), nil
}

// cancel applies and returns the fact that the order was cancelled for the
// given reason. An order not placed is refused.
func (o *order) cancel(reason string) (orderEvent, error) {
	if !o.placed {
		return nil, errNotPlaced
	}

	return o.record(orderCancelled{Reason: reason}), nil
}

// record applies fact to the order and returns it.
func (o *order) record(fact orderEvent) orderEvent {
	fact.evolve(o)

	return fact
}

func (o *order) placedWith(fact orderPlaced) {
	o.placed = true
	o.total = fact.Total
}

func (o *order) cancelledWith(fact orderCancelled) { o.reason = fact.Reason }

func (o *order) shippedWith(fact orderShipped) { o.tracking = fact.Tracking }

func (o *order) refusedWith(fact orderRefused) { o.refusal = fact.Reason }

func (o *order) draftedWith(fact *orderDrafted) { o.total = fact.Total }

func (o *order) noticedWith(fact notice) { o.notices = append(o.notices, fact.Text) }

// orderPlaced is the typed payload of the events these tests create.
type orderPlaced struct {
	Total int
}

// EventName returns the name of the event, through a value receiver.
func (orderPlaced) EventName() string { return orderPlacedName }

func (p orderPlaced) evolve(o *order) { o.placedWith(p) }

// orderCancelled is the payload of the event of a cancelled order.
type orderCancelled struct {
	Reason string
}

// EventName returns the name of the event.
func (orderCancelled) EventName() string { return orderCancelledName }

func (c orderCancelled) evolve(o *order) { o.cancelledWith(c) }

// orderShipped is the payload of the event of a shipped order.
type orderShipped struct {
	Tracking string
}

// EventName returns the name of the event.
func (orderShipped) EventName() string { return orderShippedName }

func (s orderShipped) evolve(o *order) { o.shippedWith(s) }

// orderRefused is the payload of the event of a refused order.
type orderRefused struct {
	Reason string
}

// EventName returns the name of the event.
func (orderRefused) EventName() string { return "ordering.OrderRefused" }

func (r orderRefused) evolve(o *order) { o.refusedWith(r) }

// orderDrafted is a payload whose methods have a pointer receiver, so
// that a nil *orderDrafted can be asked its name without a panic.
type orderDrafted struct {
	Total int
}

// EventName returns the name of the event.
func (*orderDrafted) EventName() string { return "ordering.OrderDrafted" }

func (d *orderDrafted) evolve(o *order) { o.draftedWith(d) }

// notice is a payload that carries the name of its event in a field, for
// the tests that need events of one payload type under several names. The
// zero notice has no name.
type notice struct {
	Name string
	Text string
}

// EventName returns the name the notice was given.
func (n notice) EventName() string { return n.Name }

func (n notice) evolve(o *order) { o.noticedWith(n) }

// recorded returns the event of the order of these tests that wraps fact,
// as a repository creates it when it saves the fact, and stops the test
// when NewAggregateEvent returns an error.
func recorded(t *testing.T, fact orderEvent, metadata ...ddd.Metadata) ddd.Event[orderEvent] {
	t.Helper()

	event, err := ddd.NewAggregateEvent(ddd.NewEntity(orderID, orderName), fact, metadata...)
	if err != nil {
		t.Fatalf("NewAggregateEvent(%#v): %v", fact, err)
	}

	return event
}
