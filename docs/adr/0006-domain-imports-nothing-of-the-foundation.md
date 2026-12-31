# The domain of a product imports nothing of the foundation

`ddd` offered an aggregate to embed: `ddd.Aggregate[E]` held the identity and the uncommitted events, `Record` created and applied an event, and a `StateChanges` table routed each payload to a state change. A product's aggregate therefore carried a type of the foundation inside its domain, and changing how it is persisted meant changing that type. We decided that the domain package of a product imports nothing of the foundation. A domain method validates, applies the fact it accepts through a local `record` and returns the fact. The events of an aggregate share a sealed interface whose unexported `evolve` only calls an unexported method of the aggregate, so the aggregate owns every assignment and an event without a state change does not compile. The persistence model wraps the fact into an event of the aggregate with `ddd.NewAggregateEvent` when it saves it, and gives each stored fact to the aggregate's exported `Evolve` when it loads it.

## Considered Options

- The embedded `ddd.Aggregate[E]` with `Record` and the `StateChanges` table: dropped, because the domain imported the foundation and the completeness of the table was checked at run time.
- An aggregate without the embed that imports `ddd` only for the table: not offered by the foundation; it keeps the import and the run-time check.
- The persistence model deciding for the handler, through a closure or an intention value passed to a `Decide` method: rejected, because the command handler would have to know how the domain decides; the handler reads as create or load, the domain method, save, publish.

## Consequences

- `ddd` keeps the event, the dispatcher, the handler shape and the specification; `Aggregate`, `Record`, `UncommittedEvents`, `CommitEvents`, `EventApplier`, `StateChanges`, `Apply`, `Entity.Equals` and `IDer` leave it.
- The version of a loaded aggregate travels in a Revision that Load returns and Save requires; neither the aggregate nor the persistence model keeps it. Save refuses a zero Revision.
- The identity of an entity inside an aggregate is assigned in the decision and carried in the fact, never created while a fact is applied, so every replay rebuilds the same entities.
