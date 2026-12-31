package es

import "github.com/diurnel/foundation/ddd"

// Revision says which stream an aggregate was loaded from and at which
// version of it. [Repository.Load] returns it and [Repository.Save]
// requires it, so the version travels with the request and neither the
// aggregate nor the repository keeps it.
//
// Load of an empty stream returns the aggregate as create builds it with a
// valid Revision at version 0, so a handler that creates an aggregate calls
// Load too, and saves the first fact with the Revision it returned:
//
//	order, revision, err := orders.Load(ctx, "o-new")
//	if err != nil {
//		return err
//	}
//
//	placed, err := order.Place(250)
//	if err != nil {
//		return err
//	}
//
//	event, err := orders.Save(ctx, revision, placed)
//
// A Save at version 0 expects the stream to be empty. Two handlers that
// create the same aggregate at once both get a Revision at version 0, and
// the Save that runs second returns [ErrConflict]. A test shows it by
// loading the empty stream a second time for its Revision alone, and
// saving with that Revision after the Save with the first one:
//
//	_, r2, _ := orders.Load(ctx, "o-new")
//
// Its fields are unexported, so only Load gives a valid one; its type
// parameter keeps the revision of an aggregate whose facts are of another
// type from compiling where a Revision[E] is expected. The zero Revision,
// which is not the Revision at version 0 of an empty stream, is the one
// Load never returns without an error, and Save refuses it with
// [ErrNoRevision]. Save refuses a Revision that a repository of another
// aggregate name returned with [ErrForeignRevision].
type Revision[E ddd.EventNamer] struct {
	stream  ddd.Entity
	version int
}
