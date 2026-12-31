package es_test

import "errors"

// The domain of the order, from here to the end of the file, is written as
// the domain package of a product is: it imports nothing of the
// foundation.

var (
	errAlreadyPlaced = errors.New("order already placed")
	errNotPlaced     = errors.New("order not placed")
)

// orderEvent is a fact of an order. The unexported evolve seals it, and
// each fact gives itself to the unexported method of the order that
// applies it.
type orderEvent interface {
	EventName() string
	evolve(o *order)
}

// orderPlaced is the fact that a customer placed the order.
type orderPlaced struct {
	Customer string
}

func (orderPlaced) EventName() string { return "ordering.OrderPlaced" }

func (f orderPlaced) evolve(o *order) { o.placedBy(f) }

// lineAdded is the fact that a line was added to the order.
type lineAdded struct {
	SKU string
}

func (lineAdded) EventName() string { return "ordering.LineAdded" }

func (f lineAdded) evolve(o *order) { o.lineAdded(f) }

// orderShipped is the fact that the order was shipped.
type orderShipped struct{}

func (orderShipped) EventName() string { return "ordering.OrderShipped" }

func (f orderShipped) evolve(o *order) { o.shipped(f) }

// order is the aggregate of these tests. It records the name of each fact
// it applied, so a test sees the order in which the facts reached it.
type order struct {
	id       string
	customer string
	status   string
	lines    []string
	applied  []string
}

// newOrder returns an order with the given ID and no fact applied.
func newOrder(id string) *order {
	return &order{id: id}
}

// place applies and returns the fact that customer placed the order. An
// order already placed is refused.
func (o *order) place(customer string) (orderEvent, error) {
	if o.status != "" {
		return nil, errAlreadyPlaced
	}

	return o.record(orderPlaced{Customer: customer}), nil
}

// addLine applies and returns the fact that a line was added. An order not
// placed is refused.
func (o *order) addLine(sku string) (orderEvent, error) {
	if o.status != "placed" {
		return nil, errNotPlaced
	}

	return o.record(lineAdded{SKU: sku}), nil
}

// Evolve applies a fact decided before, such as one the repository
// restored from the stream.
func (o *order) Evolve(fact orderEvent) { fact.evolve(o) }

// record applies fact and returns it.
func (o *order) record(fact orderEvent) orderEvent {
	fact.evolve(o)

	return fact
}

func (o *order) placedBy(fact orderPlaced) {
	o.customer = fact.Customer
	o.status = "placed"
	o.applied = append(o.applied, fact.EventName())
}

func (o *order) lineAdded(fact lineAdded) {
	o.lines = append(o.lines, fact.SKU)
	o.applied = append(o.applied, fact.EventName())
}

func (o *order) shipped(fact orderShipped) {
	o.status = "shipped"
	o.applied = append(o.applied, fact.EventName())
}
