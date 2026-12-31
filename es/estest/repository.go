package estest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/diurnel/foundation/ddd"
	"github.com/diurnel/foundation/es"
)

// NewRepository returns an [es.AggregateRepository] for the tests of a
// slice: a repository of es over a store in memory, built by
// [NewEventStore], that fails tb when a handler applied a fact to an
// aggregate and did not save it.
//
// A handler of a command loads the aggregate, calls the one method of the
// domain that applies the fact and returns it, and saves that fact, as the
// command-handler rule of ddd says. NewRepository relies on that rule: it
// checks one fact per command. A handler that applies two facts to one
// aggregate and saves them one after the other fails the test at its first
// Save, because the aggregate holds both facts and the replay of the stream
// up to the saved event holds one; its second Save, with the same
// [es.Revision], returns an error that matches [es.ErrConflict].
//
// Each aggregate Load returns is remembered with its revision. After a Save
// that succeeds, the repository rebuilds a fresh aggregate with create from
// the stream up to the saved event, and marks as saved the first aggregate
// loaded with that revision and not saved yet that [reflect.DeepEqual]
// finds equal to it. When none is equal, a fact was applied that was not
// saved, and it fails tb with [testing.TB.Errorf], printing the replayed
// aggregate and each one loaded with that revision. After a Save that
// returns an error, it rebuilds the stream up to the version of the
// revision, gives the refused fact to its Evolve, and spares the first
// aggregate loaded with that revision and not saved yet that equals it:
// its handler applied a fact that the store refused. When none is equal,
// it spares none.
//
// When the test ends, a function registered with [testing.TB.Cleanup]
// compares each aggregate Load returned and not spared with its stream
// again: one never saved with the stream as it was loaded, one saved with
// the stream up to the event it saved. An aggregate loaded only to be read
// passes.
//
// The comparison uses [reflect.DeepEqual], so an aggregate that holds a
// func, or a float that is NaN, never equals its replay: the aggregate of
// a domain holds plain data. The repository remembers each aggregate Load
// returned until the test ends.
//
// The repository encodes each fact with encoding/json, as marshaling.JSON
// does, and decodes it into a new value when it replays the stream. A
// replay then shares no slice or map with the fact the handler saved, and
// a fact that JSON cannot round-trip, such as one with an unexported
// field, fails the test as it would break the aggregate in production:
// the replay differs from the aggregate that applied it. A stream that
// does not decode makes Load return an error that matches
// [es.ErrBrokenStream]. Save returns an error when two fact types of the
// aggregate share one EventName: the name is a string a method returns,
// so the compiler cannot prove that two types never share it.
//
// A is a pointer type, as for [es.NewAggregateRepository]. NewRepository
// calls [testing.TB.Fatal] when name is empty or create is nil, and
// returns nil after it, for a tb whose Fatal returns: the compiler cannot
// refuse an empty string or a nil function. Load returns an error that
// matches [es.ErrIncompleteRepository] when create returns a nil aggregate
// while the repository replays the stream to count its version; the
// compiler cannot refuse a create that returns nil either. The repository
// is safe for concurrent use: one lock guards the remembered aggregates,
// and Load and Save hold it while they run.
func NewRepository[A interface {
	*T
	es.Evolver[E]
}, E ddd.EventNamer, T any](tb testing.TB, name string, create func(id string) A) es.AggregateRepository[A, E] {
	tb.Helper()

	if name == "" || create == nil {
		tb.Fatal("estest: NewRepository needs an aggregate name and a create function")

		return nil
	}

	store := NewEventStore()
	facts := &codec[E]{types: factTypes{}}
	inner, innerErr := es.NewAggregateRepository[A, E](name, create, store, facts)
	reader, readerErr := es.NewStreamReader[E](name, store, facts)

	if err := errors.Join(innerErr, readerErr); err != nil {
		tb.Fatal("estest: building the repository: ", err)

		return nil
	}

	repository := &repository[A, E]{
		t:        tb,
		inner:    inner,
		replayer: replayer[A, E]{create: refusingNil(create), reader: reader},
	}
	tb.Cleanup(repository.verify)

	return repository
}

// repository is the [es.AggregateRepository] of [NewRepository]. mu
// guards handouts, and Load and Save hold it while they run, so the
// version Load counts is the one of the revision it returns.
type repository[A es.Evolver[E], E ddd.EventNamer] struct {
	t        testing.TB
	mu       sync.Mutex
	inner    *es.Repository[A, E]
	replayer replayer[A, E]
	handouts handouts[A, E]
}

// Load loads the aggregate with the inner repository and remembers it
// with its revision and the version of its stream.
func (r *repository[A, E]) Load(ctx context.Context, id string) (A, es.Revision[E], error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	aggregate, revision, err := r.inner.Load(ctx, id)
	if err != nil {
		return aggregate, revision, err
	}

	_, version, err := r.replayer.rebuild(ctx, id, math.MaxInt)
	if err != nil {
		var zero A

		return zero, es.Revision[E]{}, err
	}

	r.handouts.add(&handout[A, E]{aggregate: aggregate, revision: revision, id: id, version: version})

	return aggregate, revision, nil
}

// Save saves fact with the inner repository. When the inner Save returns
// an error, Save spares the aggregate loaded with revision that equals
// its stream with fact applied; otherwise it marks as saved the aggregate
// loaded with revision that equals the replay of its stream, or fails the
// test.
func (r *repository[A, E]) Save(ctx context.Context, revision es.Revision[E], fact E) (ddd.Event[E], error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	event, err := r.inner.Save(ctx, revision, fact)
	if err != nil {
		r.spare(ctx, revision, fact)

		return event, err
	}

	r.confirm(ctx, revision, event)

	return event, nil
}

// spare rebuilds the aggregate of revision from its stream up to the
// version of revision, gives it fact, and spares the first aggregate
// loaded with revision, not saved yet, that equals it. A nil fact was
// applied to no aggregate, so it spares none.
func (r *repository[A, E]) spare(ctx context.Context, revision es.Revision[E], fact E) {
	candidates := r.handouts.unsaved(revision)
	if len(candidates) == 0 || any(fact) == nil {
		return
	}

	origin := candidates[0]

	replayed, _, err := r.replayer.rebuild(ctx, origin.id, origin.version)
	if err != nil {
		r.t.Errorf("estest: replaying %q after a Save that failed: %v", origin.id, err)

		return
	}

	replayed.Evolve(fact)
	candidates.mark(replayed, spared)
}

// confirm rebuilds the aggregate of event from its stream up to event and
// marks as saved the first aggregate loaded with revision, not saved yet,
// that equals it; when none does, it fails the test.
func (r *repository[A, E]) confirm(ctx context.Context, revision es.Revision[E], event ddd.Event[E]) {
	metadata := event.Metadata()

	version, ok := metadata.Get(es.StreamVersionKey).(int)
	if !ok {
		r.t.Errorf("estest: the event %s %q of %s %q holds no int under %s", event.EventName(), event.ID(), event.AggregateName(), event.AggregateID(), es.StreamVersionKey)

		return
	}

	replayed, _, err := r.replayer.rebuild(ctx, event.AggregateID(), version)
	if err != nil {
		r.t.Errorf("estest: replaying %s %q after Save: %v", event.AggregateName(), event.AggregateID(), err)

		return
	}

	candidates := r.handouts.unsaved(revision)
	if candidates.mark(replayed, saved) {
		return
	}

	r.t.Errorf("estest: Save of %s at version %d: no aggregate loaded with its revision equals the replay of its stream, so a fact was applied and not saved (one fact per command)\nreplayed: %+v\nloaded:   %s",
		event.EventName(), version, replayed, candidates)
}

// verify compares each aggregate Load returned and not spared with its
// stream, at the end of the test, and fails the test for each one that
// differs.
func (r *repository[A, E]) verify() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, handed := range r.handouts.checked() {
		r.check(handed)
	}
}

// check compares handed with its stream up to the version it was loaded
// at, or up to the event it saved, and fails the test when they differ.
func (r *repository[A, E]) check(handed *handout[A, E]) {
	upTo := handed.upTo()

	replayed, _, err := r.replayer.rebuild(context.Background(), handed.id, upTo)
	if err != nil {
		r.t.Errorf("estest: replaying %q at the end of the test: %v", handed.id, err)

		return
	}

	if handed.equals(replayed) {
		return
	}

	r.t.Errorf("estest: the aggregate %q loaded at version %d differs from its stream up to version %d, so a fact was applied and not saved\nreplayed: %+v\nloaded:   %+v",
		handed.id, handed.version, upTo, replayed, handed.aggregate)
}

// refusingNil returns a function that calls create and returns an error
// that matches [es.ErrIncompleteRepository] when create returns a nil
// aggregate. The compiler cannot refuse a create that returns nil: nil is
// a value of a pointer type.
func refusingNil[A interface {
	*T
	es.Evolver[E]
}, E ddd.EventNamer, T any](create func(id string) A) func(id string) (A, error) {
	return func(id string) (A, error) {
		aggregate := create(id)
		if aggregate == nil {
			return aggregate, fmt.Errorf("%w: create returned a nil aggregate for %q", es.ErrIncompleteRepository, id)
		}

		return aggregate, nil
	}
}

// replayer rebuilds an aggregate from its stream.
type replayer[A es.Evolver[E], E ddd.EventNamer] struct {
	create func(id string) (A, error)
	reader *es.StreamReader[E]
}

// rebuild creates the aggregate id and gives it the facts of its stream up
// to the version upTo, and returns it with the number of facts it was
// given.
func (p replayer[A, E]) rebuild(ctx context.Context, id string, upTo int) (A, int, error) {
	aggregate, err := p.create(id)
	progress := replay[A, E]{aggregate: aggregate, upTo: upTo, err: err}

	for event, err := range p.reader.Read(ctx, id, 1) {
		progress = progress.with(event, err)
	}

	return progress.aggregate, progress.applied, progress.err
}

// replay is the progress of a rebuild: the aggregate, the version it stops
// at, the number of facts it was given, and the error that stopped it.
type replay[A es.Evolver[E], E ddd.EventNamer] struct {
	aggregate A
	upTo      int
	applied   int
	err       error
}

// with gives the payload of event to the aggregate while the replay has
// not reached upTo, or keeps err when reading the event failed.
func (p replay[A, E]) with(event ddd.Event[E], err error) replay[A, E] {
	if p.err != nil || p.applied >= p.upTo {
		return p
	}

	if err != nil {
		p.err = err

		return p
	}

	p.aggregate.Evolve(event.Payload())
	p.applied++

	return p
}

// handouts lists the aggregates Load returned, in the order it returned
// them.
type handouts[A es.Evolver[E], E ddd.EventNamer] []*handout[A, E]

// add appends handed.
func (h *handouts[A, E]) add(handed *handout[A, E]) {
	*h = append(*h, handed)
}

// checked returns the aggregates the end of the test compares with their
// stream: all but the spared ones.
func (h handouts[A, E]) checked() handouts[A, E] {
	return slices.DeleteFunc(slices.Clone(h), func(handed *handout[A, E]) bool {
		return handed.outcome == spared
	})
}

// unsaved returns the aggregates loaded with revision and neither saved
// nor spared yet.
func (h handouts[A, E]) unsaved(revision es.Revision[E]) handouts[A, E] {
	return slices.DeleteFunc(slices.Clone(h), func(handed *handout[A, E]) bool {
		return !handed.awaits(revision)
	})
}

// mark gives outcome to the first aggregate equal to replayed, and reports
// whether one was.
func (h handouts[A, E]) mark(replayed A, outcome outcome) bool {
	index := slices.IndexFunc(h, func(handed *handout[A, E]) bool {
		return handed.equals(replayed)
	})
	if index < 0 {
		return false
	}

	h[index].outcome = outcome

	return true
}

// String prints each aggregate with %+v, separated by a semicolon.
func (h handouts[A, E]) String() string {
	printed := make([]string, 0, len(h))
	for _, handed := range h {
		printed = append(printed, fmt.Sprintf("%+v", handed.aggregate))
	}

	return strings.Join(printed, "; ")
}

// outcome is what became of an aggregate Load returned.
type outcome int

const (
	// pending is an aggregate whose fact was neither saved nor refused.
	pending outcome = iota
	// saved is an aggregate whose fact a Save stored.
	saved
	// spared is an aggregate whose fact a Save refused with an error.
	spared
)

// handout is an aggregate Load returned: the revision and the version it
// was loaded at, the ID of its stream, and what became of its fact.
type handout[A es.Evolver[E], E ddd.EventNamer] struct {
	aggregate A
	revision  es.Revision[E]
	id        string
	version   int
	outcome   outcome
}

// awaits reports whether h was loaded with revision and is still pending.
func (h *handout[A, E]) awaits(revision es.Revision[E]) bool {
	return h.outcome == pending && h.revision == revision
}

// equals reports whether the aggregate of h equals replayed.
func (h *handout[A, E]) equals(replayed A) bool {
	return reflect.DeepEqual(h.aggregate, replayed)
}

// upTo returns the version of the stream the aggregate of h matches: the
// one it was loaded at, or the one after when its fact was saved.
func (h *handout[A, E]) upTo() int {
	if h.outcome == saved {
		return h.version + 1
	}

	return h.version
}
