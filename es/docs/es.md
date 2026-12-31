# ES

This document gives the reasons behind `es` and the details of each part. The package documentation, `go doc github.com/diurnel/foundation/es`, states the rules this document starts from: the command handler, snapshots, the errors and the panics. The doc comment of each identifier is the reference for that identifier.

## The problem

An aggregate whose domain imports nothing of the foundation, as `ddd` describes it, applies its own facts and exposes an `Evolve` that applies a fact decided before. Something has to store each fact it returns and rebuild the aggregate from those facts on the next request, and two requests that change the same aggregate at once must never both win, one fact overwriting the other unseen.

`es` is the persistence model that does it: it stores the aggregates of `ddd` as streams of events and rebuilds them by replaying their streams. It imports the Go standard library and `ddd`, the one capability package whose model it persists, and nothing else of the foundation. What needs a database or an encoding it declares as a port: the `EventStore` keeps the streams, and the `Codec` encodes the payloads.

## The repository

`NewAggregateRepository` returns a `Repository`, the `AggregateRepository` of the aggregates `A` whose facts are of type `E`:

```go
orders, err := es.NewAggregateRepository[*Order, OrderEvent]("ordering.Order", NewOrder, store, codec)
if err != nil {
	return err
}
```

- The name, here `ordering.Order`, is the aggregate name of every stream of the repository and of every event it saves.
- `create`, here `NewOrder`, builds an aggregate with the given ID and no fact applied, as the domain does before its first command.
- `store` is an `EventStore`, the port an adapter for a database implements; `estest.NewEventStore` keeps the streams in memory, for tests.
- `codec` is a `Codec`. Its method set is the one of `*marshaling.Registry`, which satisfies it without `es` importing `marshaling`; any other encoding fits the same two methods.

`A` is constrained to a pointer type that is an `Evolver[E]`: an aggregate whose `Evolve` has a value receiver would change a copy, and does not compile as `A`. `E` is the sealed interface of the facts of the aggregate, so a fact of another aggregate does not compile where a fact of this one is expected.

`Load` creates the aggregate, gives each stored fact to its `Evolve`, in stream order, and returns it with a `Revision`. `Save` wraps one fact into an event of the aggregate with `ddd.NewAggregateEvent`, encodes its payload, appends it to the stream under the revision, and returns the event. `Save` applies nothing: the domain method already applied the fact when it returned it, so the aggregate never holds a fact twice. Each stored event is a `StoredEvent`: the `ddd.EventRecord` of the event, the name of its payload, the payload as the codec encoded it, and its version in its stream.

The repository keeps nothing between calls and is immutable once built, so one repository serves every request, from as many goroutines as the store, the codec and the snapshot store allow.

## A command handler

A command handler loads the aggregate, calls exactly one command method of the domain, saves the one fact that method returned with the revision `Load` returned, and publishes the event `Save` returned:

```go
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

		return command.OrderID, domainEvents.Publish(ctx, event)
	}
}
```

The handler decides nothing: the domain method decided, and the handler carries the fact from the domain to the store and the event from the store to the dispatcher.

A handler that creates an aggregate calls `Load` too, as the doc comments of `Load` and `Revision` state. There is no separate path for a new aggregate, so a handler reads the same whether the aggregate exists or not, and a second request that creates the same aggregate meets the conflict below.

One `Save` writes one fact. A command whose outcome needs two facts is two commands, or one fact that says both: a handler that applied two facts would save the first with the revision and the second with the same revision, which returns `ErrConflict`, as the next sections say.

## Revision

A `Revision` says which stream an aggregate was loaded from and at which version of it. `Load` returns it and `Save` requires it, so the version travels with the request, and neither the aggregate nor the repository keeps it. An aggregate that held its version would carry a field of persistence inside the domain, which ADR-0006 refuses; a repository that held it would need a lock and a memory per aggregate, and could not serve every request from one instance.

Its fields are unexported, so only `Load` gives a valid one, and its type parameter keeps the revision of an aggregate whose facts are of another type from compiling where a `Revision[E]` is expected. Two mistakes are still possible, and `Save` refuses each with a sentinel error, appending nothing:

- The zero `Revision`, which any code can write, is the one `Load` never returns without an error: `Save` returns `ErrNoRevision`. It is not the revision of an empty stream, which is valid, as the doc comment of `Revision` states.
- A revision that a repository of another aggregate name returned, whose facts are of the same type: `Save` returns `ErrForeignRevision`, since the fact would go into a stream of another aggregate.

## Conflicts

`Save` appends its event expecting the stream to be at the version of the revision, and the `EventStore` checks that version and writes the event in one atomic operation. When another save wrote to the stream since the `Load` that returned the revision, the store writes nothing and returns `ErrConflict`. Of two saves with revisions at the same version, one succeeds and the other returns `ErrConflict`, so a second `Save` with the same revision always returns it.

The handler returns the conflict to its caller, which may run the command again: `Load` then rebuilds the aggregate with the fact that won, and the domain method decides on that state. `es` holds no retry helper, since whether a command may run again is a decision of the business.

The store numbers nothing: `Save` sets the version of the event, one more than the version of the revision, and the store compares and keeps it.

## Reading a stream

A `StreamReader`, built by `NewStreamReader`, yields the restored events of a stream from a version on, each as a `ddd.Event[E]`, for a projection or a tool that needs the events rather than the aggregate they rebuild. `Load` reads each stream through one, so the events a reader yields are the ones `Load` gives to `Evolve`:

```go
reader, err := es.NewStreamReader[OrderEvent]("ordering.Order", store, codec)
if err != nil {
	return err
}

for event, err := range reader.Read(ctx, "o-1", 1) {
	if err != nil {
		return err
	}

	project(event)
}
```

`Read` is lazy: it reads the store only when the sequence is ranged over. It refuses to restore a stream that is not as it was saved, with `ErrBrokenStream`: versions that are not consecutive, an event of another aggregate, a payload that cannot be decoded or is not a fact of `E`, or a payload whose name differs from the name stored with it. A stream edited by hand is then reported, never replayed as if it were whole. What it cannot see, such as a last event deleted or a payload edited into another one that still decodes, would need a hash chain over the events, which the package does not hold.

A payload the codec decodes into a pointer is dereferenced once, so a fact reaches `Evolve` and a handler as the value the domain returned; `Save` refuses a fact whose dynamic type is a pointer with `ErrPointerFact` for the same reason. A recorded event and a restored one then hold the same type, and `ddd.On` treats them alike.

## Metadata and the stream version

The version of an event in its stream is not a field of the event: `ddd` knows no stream. `es` keeps it in the metadata of the event, as an `int`, under `StreamVersionKey`, whose value is `stream-version`. The event `Save` returns holds the version it was appended at, and each event `Read` yields, and so each event `Load` replays, holds the version it was stored at, in place of any value the stored metadata held under that key. A projection or a policy reads it with `event.Metadata().Get(es.StreamVersionKey)`.

`WithMetadata` gives a repository a function that reads the metadata of each new event from the context of its `Save`, such as a correlation ID:

```go
orders, err := es.NewAggregateRepository[*Order, OrderEvent]("ordering.Order", NewOrder, store, codec,
	es.WithMetadata[*Order, OrderEvent](func(ctx context.Context) ddd.Metadata {
		return ddd.Metadata{"correlation-id": correlationID(ctx)}
	}),
)
```

An `Option` is generic over the aggregate and its facts, so an option built for another repository does not compile.

## Snapshots

### A snapshot is a last-resort cache

A long stream makes `Load` slow, and a snapshot of the aggregate shortens it: `Load` starts from the state kept at a version of the stream and replays only the events after it. A snapshot is a last-resort cache, never a part of the model (Martin Dilger, *Understanding Eventsourcing*, chapters 7 and 34). A stream bounded by the business comes first: closing the books of a period, as an accounting period is closed and its balance opens the next one, ends a stream and starts a new one whose first fact carries what the next period needs, so no stream grows without end. A snapshot is for the stream the business cannot bound, taken as a last resort, and only when its length is measured to hurt.

Because it is a cache, a snapshot never changes the aggregate `Load` returns: whatever happens to it, `Load` returns the aggregate the whole stream builds, and writes nothing.

### Configuring snapshots

`NewSnapshots` returns the `Snapshots` of an aggregate: the name the state is encoded under, the `SnapshotStore` that keeps one snapshot per stream, the `Codec` that encodes the state, a `state` function that returns the state of an aggregate, a `restore` function that rebuilds the aggregate from a state, and the version of the shape of that state. `WithSnapshots` gives them to the repository, with a function that receives why a snapshot was dropped:

```go
snapshots, err := es.NewSnapshots("ordering.OrderState", estest.NewSnapshotStore(), codec, StateOf, RestoreOrder, 1)
if err != nil {
	return err
}

orders, err := es.NewAggregateRepository[*Order, OrderEvent]("ordering.Order", NewOrder, store, codec,
	es.WithSnapshots[*Order, OrderEvent](snapshots, func(err error) { log.Print(err) }),
)
```

The state is a type of its own, not the aggregate: the aggregate keeps its fields unexported, and the domain exports the two functions that cross between them.

A `StoredSnapshot` holds two numbers. `Version` is the version of the shape of the state: a change to the state that old snapshots cannot be decoded into is made with a new version, and `Load` ignores a snapshot of another version and replays the whole stream. `StreamVersion` is the version of the stream the state was taken at. Its `EventID` is the ID of the event at that version.

### The snapshotter reacts to a saved event

A snapshot is taken as a reaction to a saved and published event, never by the command handler. `NewSnapshotter` returns a `ddd.EventHandler` that is subscribed to the dispatcher on which the handlers publish:

```go
snapshotter, err := es.NewSnapshotter(orders, es.EveryEvents[OrderEvent](100), func(err error) { log.Print(err) })
if err != nil {
	return err
}

err = domainEvents.Subscribe(snapshotter)
```

When its `Policy` is satisfied by the event, the snapshotter loads the aggregate through the repository, from what is stored and never from an aggregate a handler holds, and writes its state with the version `Load` returned as its `StreamVersion`. Three functions build a policy:

- `EveryEvents(n)` is satisfied by an event whose stream version is a multiple of `n`.
- `OnTerminal(terminal)` is satisfied by an event whose payload makes `terminal` return true, such as the fact that closes the life of an aggregate.
- `AnyPolicy(policies...)` is satisfied when one of its policies is.

Each returns the zero `Policy` for an argument that cannot work, and `NewSnapshotter` refuses it with `ErrIncompleteSnapshotter`, as it refuses a repository built without `WithSnapshots`.

The command never waits for a snapshot and never fails because of one: when loading, encoding or writing fails, the snapshotter gives the error to its `onError` and returns nil, so the publish and the command go on. A snapshot not taken costs the next `Load` a longer replay, and nothing else.

`OnTerminal` takes a snapshot on the terminal event only, and a stream that ended receives no new event. After the shape of the state changes, with a new version given to `NewSnapshots`, `Load` skips the old snapshot of such a stream, and no snapshot of the new shape is ever written: every `Load` of that stream replays it whole, unless another policy of the snapshotter fires on that stream. The aggregate stays correct; only the cache is lost.

### Where to write snapshots

The snapshotter runs inside `Publish`, which is synchronous and relies on the transaction of the cycle to undo what its handlers did when a later handler fails. When a handler after the snapshotter fails, or the commit fails, the cycle rolls the event back, while a snapshot written outside that transaction stays. `Load` stays correct, because the event ID check drops that snapshot and replays the whole stream. The store keeps a snapshot only when its `StreamVersion` is higher than the one kept, so the dropped snapshot is replaced only by one taken at a higher version: a snapshot taken after the retried event, at the same version, is ignored, and every `Load` replays the whole stream until a later event satisfies the policy. With `OnTerminal`, that later event never comes.

So keep the `SnapshotStore` in the transaction of the `EventStore` where the database allows it: Postgres or SQLite with both in one database, or MongoDB with a multi-document transaction. Where it does not, run the snapshotter after the commit, from an after-commit hook or an outbox of the product. Subscribing the snapshotter last narrows the case to a failing commit, but does not cover it. A store whose append is committed at once, such as KurrentDB, never rolls the event back, and the question does not arise.

### The event ID check

A snapshot taken after an event that was later undone, such as an append inside a transaction rolled back after the publish, would hold a fact the stream does not, and every later `Load` would start from a false state. `Load` therefore reads the stream from the `StreamVersion` of the snapshot and checks that the event there still has the snapshot's `EventID`. When it has not, or when the snapshot cannot be read or decoded, has another name, or makes `restore` return a nil aggregate, `Load` drops it: it gives an error that matches `ErrUnusableSnapshot` to the function of `WithSnapshots`, and replays the whole stream. The events before the `StreamVersion` are trusted as the `EventStore` contract keeps them: a stream is append-only and the ID of each event is unique, so the event the snapshot was taken after, still in its place, vouches for those before it.

The `SnapshotStore` keeps, per stream, the snapshot with the highest `StreamVersion`, so two snapshots written at once leave the newer one.

## Where a mistake fails

| Mistake | Where it fails |
| --- | --- |
| An aggregate whose `Evolve` has a value receiver | Compile time: `A` is constrained to a pointer type. |
| A fact of another aggregate given to `Save` | Compile time: the fact is not an `E`. |
| A `Revision` of a repository whose facts are of another type | Compile time: a `Revision[E1]` is not a `Revision[E2]`. |
| An option built for another repository | Compile time: an `Option[A, E]` of another `A` or `E` does not fit. |
| An empty name, a nil `create`, store or codec, or a nil option given to `NewAggregateRepository` | When the application starts: `ErrIncompleteRepository`. |
| An empty name, or a nil store or codec, given to `NewStreamReader` | When the application starts: `ErrIncompleteReader`. |
| A snapshot configuration with a missing argument, or a snapshotter without snapshots or policy | When the application starts: `ErrIncompleteSnapshotter`. |
| The zero `Revision` given to `Save` | Run time: `ErrNoRevision`. |
| A revision of another aggregate name given to `Save` | Run time: `ErrForeignRevision`. |
| A fact held by pointer given to `Save` | Run time: `ErrPointerFact`. |
| An empty aggregate ID given to `Load` or `Read` | Run time: `ErrNoAggregate`. |
| Two saves on the same version of a stream | Run time: the second returns `ErrConflict`. |
| A stream edited by hand | Run time: `ErrBrokenStream`. |
| A fact applied and not saved | In the tests of the handler: `estest.NewRepository` fails the test. |

The run-time cases are not caught at compile time because the language cannot express them: whether a value is nil or empty, what the dynamic type of an interface is, and what a store holds are known only when the program runs. The doc comment of each sentinel error says why.

## Errors

Every error the package originates matches one of ten sentinel errors under `errors.Is`; `go doc` lists them and the doc comment of each says when it is returned and why the compiler cannot refuse it. An error of the store or the codec is wrapped, so `errors.Is` and `errors.As` still reach it.

## Testing with `estest`

The package `estest` holds hand-written test doubles. `estest.NewEventStore` and `estest.NewSnapshotStore` keep streams and snapshots in memory, with the same guarantees an adapter gives: two appends that expect the same version never both succeed, and the snapshot kept is the one with the highest `StreamVersion`.

`estest.NewRepository` returns an `AggregateRepository` for the tests of a slice. It fails the test when a handler applied a fact to an aggregate and did not save it, which a test that checks only the published events would miss:

```go
func TestPlaceOrder(t *testing.T) {
	orders := estest.NewRepository[*Order, OrderEvent](t, "ordering.Order", NewOrder)
	domainEvents := ddd.NewEventDispatcher[OrderEvent]()

	if _, err := placeOrder(orders, domainEvents)(t.Context(), PlaceOrder{OrderID: "o-1", Total: 250}); err != nil {
		t.Fatal(err)
	}
}
```

After each `Save`, it replays the stream up to the saved event into a fresh aggregate and compares it with the aggregate the handler loaded; when the test ends, it compares every aggregate it handed out, except one spared after a `Save` that failed, with its stream again. It relies on the command-handler rule: one command method, one fact, one `Save` per command. A handler that applies two facts to one aggregate fails the test at its first `Save`, because the aggregate holds both facts and the replay holds one, and its second `Save` with the same revision returns `ErrConflict`. The doc comment of `NewRepository` gives the details of the comparison.

`NewRepository` encodes each fact with `encoding/json`, so a fact that JSON cannot round-trip, such as one with an unexported field, fails the test as it would break the aggregate in production. The doc comment of `NewRepository` gives the rest.

## What the package does not do

- It saves one fact per `Save`; it has no call that saves several facts at once.
- It does not retry a command after a conflict: the handler returns `ErrConflict`.
- It delivers no event to consumers from the stream: the stream serves persistence and rebuilding, and the handler publishes the event `Save` returns.
- It opens no transaction and does not say how one reaches the stores.
- It holds no store for a real database: an adapter implements `EventStore` and `SnapshotStore`.
- It does not detect a deleted last event or a payload edited into another fact that still decodes.
- It writes no log, metric or trace: errors that do not fail the caller go to the functions it was given.
