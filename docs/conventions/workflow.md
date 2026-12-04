# Workflows

A workflow coordinates independent business actions with persistent stages, an external approval or wait, retries, or recovery after a restart ([ADR 0003](../adr/0003-commands-queries-workflows.md)). A single command or query is not a workflow, however many SQL statements it runs. [leanflow](https://github.com/tung-dnt/leanflow) supplies the runner (package `workflow`), and its `pgstore` module the PostgreSQL store over the generic `workflow_entities` table and the driver that re-runs due entities. The template ships neither the table nor a driver: when the first workflow lands, `go get github.com/tung-dnt/leanflow/pgstore`, copy its migration (`migrations/0001_workflow_entities`, also embedded as `pgstore.Migrations`) into `internal/external/db/migrations` with `just migrate-new`, run `just sqlc-gen`, and start the driver in `internal/server`. A workflow lives in `internal/<domain>/workflows`: it writes only its definition and its steps, the steps call the commands and queries of the domain (in `Commit` with `q.WithTx(tx)`), and the adapters call the workflow and never write a status themselves. Domain tables stay typed and are written through sqlc inside `Commit`.

**Do:** model the orchestration as a definition with named states and edges. Use ordinary actions for the work of a step and plain queries for reads.

**Don't:** write a workflow for one action, a store, a polling loop, a goroutine or a retry loop in a domain, add an in-memory queue or checkpoint, duplicate status-switch logic, or write workflow status from an adapter or `OnError`. Transition through the runner.

Before writing a definition, identify the stable key; initial, idle, failed and final states; all normal and error transitions; idempotency and retry policy; transaction and external-effect boundaries; and how a crash between `Do` and `Commit` resumes (from the stored status).

## Define the graph in the domain

Keep the definition and callbacks in the package of the domain that owns the entity: `internal/<domain>/workflows/<concern>.go`, with steps in `<concern>_<step>.go` when they are long. In a domain that goraph generates from specs, `workflows/` is compiler-owned: describe the workflow in `specs/features/<feature>/workflows/<workflow>.yaml` instead ([goraph skill](../../.omp/skills/goraph/SKILL.md)). The graph is declarative: one initial edge (`From == ""`), named states, optional guards, Do and Commit callbacks, retry policy and an error-decision function. It is not an event registry or handler map. The entity is `*pgstore.Instance[P]`: `ID`, `ParentID`, `Status`, `Attempts`, `Cause` and a `Payload` of your type `P`, saved as JSON with every transition.

```go
type recordData struct {
    Title string `json:"title"`
}

type Record = pgstore.Instance[recordData]

func definition(steps *steps) workflow.Definition[*Record, pgx.Tx] {
    return workflow.Definition[*Record, pgx.Tx]{
        Name:   "record",
        Idles:  []workflow.State{"awaiting-decision"},
        Finals: []workflow.State{"complete"},
        Failed: "failed",
        Transitions: []workflow.Transition[*Record, pgx.Tx]{
            {To: "ready", Commit: steps.create}, // the sole initial edge
            {From: "ready", To: "awaiting-decision", Do: steps.prepare, Commit: steps.savePrepared,
                CountsAttempt: true, Retry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: time.Second}},
            {From: "awaiting-decision", To: "complete", Do: steps.applyDecision, Commit: steps.saveDecision},
            {From: "ready", To: "failed", When: workflow.Never[*Record], Commit: steps.recordFailure},
            {From: "awaiting-decision", To: "failed", When: workflow.Never[*Record], Commit: steps.recordFailure},
        },
    }
}
```

Exactly one initial edge is required and its target cannot be final. Failed and final states are terminal; idle states have outgoing edges used only by `Advance` (or by a join, below). Every target must be a declared state. Guards for transitions from the same state must select at most one edge at runtime; ambiguity is an error. Declare error-only Fail/Move edges and guard them with `workflow.Never` so normal routing cannot take them.

## Wire it once

Build the definition, its store and its orchestrator, then register the orchestrator on the process's driver:

```go
def := definition(steps)
store, err := pgstore.NewStore[recordData](pool, def)
if err != nil {
    return fmt.Errorf("record store: %w", err)
}
flow, err := workflow.New(def, store)
if err != nil {
    return fmt.Errorf("record workflow: %w", err)
}
if err := pgstore.Register(driver, flow); err != nil {
    return fmt.Errorf("register record workflow: %w", err)
}
```

The driver comes from `pgstore.NewDriver(pool, pgstore.DriverConfig{LeaseTTL, PollInterval, Backoff, Batch})`; every field is positive. Register every workflow before `driver.Run(ctx)`. The process owner runs the driver and joins it on shutdown, as described in [Background work](background-work.md).

## Persistence is the correctness boundary

`NewStore` implements the `Entity` contract on `workflow_entities`: `Insert` is idempotent on the key; `Transition` locks the row, compares the expected status, runs `Commit` and writes the new status in one transaction. A `Commit` error rolls back every callback write and the status. A peer that moved the entity first gets `workflow.ErrConflict`; it is never overwritten. `Load` of an unknown id wraps `pgstore.ErrNotFound`.

A transition's `Do` runs outside the transaction and can be repeated after a failed commit, conflict, crash or lost acknowledgement. **Do:** make it replay-safe: stable external idempotency keys, repeatable reads, deterministic preparation. Put every database write in `Commit(ctx, tx, entity)` and write only through `tx` with sqlc's `WithTx`. Queue external side effects durably in the same commit when they cannot join the database transaction.

**Don't:** perform non-idempotent external effects in `Do`, or open a second transaction or use pool-backed queries in `Commit`.

## Start, then run inline or in the background

`Start(ctx, key, entity)` uses a stable idempotency key equal to the entity's ID. It inserts once and runs the initial edge's `Commit` in the same transaction; a duplicate reports `Existing` and leaves the stored entity untouched. `Start` does not run `Do` or later transitions. After it, the caller picks per call:

```go
result, err := flow.Start(ctx, rec.ID, rec)
if err != nil {
    return fmt.Errorf("start record: %w", err)
}
if result.Outcome != workflow.Advanced {
    return nil // Existing: an earlier request already started it
}

// Inline: the request needs the outcome. Same lease as the driver.
res, err := driver.RunNow(ctx, rec.ID)
// Background: return now and let the driver run it.
driver.Wake()
```

**Do:** use `RunNow` when the response depends on the result and the steps are short; use `Wake` when the work can outlast the request. Call either only after `Start` returned. `RunNow` returns `ErrNotFound` for an unknown id, `ErrNotDue` before the entity's `next_run_at`, and an `ErrYield` error while another run holds it. A request that cannot finish the entity leaves it due, and the driver picks it up.

`Run(ctx, id)` on the orchestrator drives automatic transitions until idle/final, no eligible transition, an error decision or its transition limit; the driver and `RunNow` call it for you. `Advance(ctx, id, target, payload)` is for an authorized external decision: it requires an idle entity, takes exactly one matching edge, passes the payload to that edge's `Do`, and does not continue running. Call `driver.Wake()` or `RunNow` after it. At the HTTP boundary, authenticate and authorize the actor before calling `Advance`; the runner enforces edge validity, not permissions. Validate the decision payload in the owning domain.

## Lease rule

A run holds its entity under a lease of `LeaseTTL`, and only the holder may move it. A step must finish well inside `LeaseTTL` (the driver gives a run about 80% of it). **Do:** split long work into steps; for big data, keep a cursor in the payload and let each step process one chunk. **Don't:** hold a step open for minutes, or lengthen `LeaseTTL` to fit a slow step.

## Timeouts, cancellation and versions

- `Transition.Timeout` bounds `Do`. A `Do` that runs past it fails with `workflow.ErrHandlerTimeout`, and `OnError` decides it like any other failure. Keep it below four fifths of `LeaseTTL`.
- `store.Cancel(ctx, id)` stops an entity in its current state. The driver runs it no more, its running step is not written, and a cancelled child counts as finished for its parent's join. Runs report `workflow.Cancelled` with `workflow.ErrCancelled`.
- `Definition.Version` is stamped on each entity at `Start`, and only that version runs it. When you change a graph, add a definition with the next version, and keep registering the old one until its entities finish. Call `driver.Advance(ctx, id, to, payload)` to move an entity with its own version; it wakes the driver.

## Children and joins

A parent fans out by starting child entities inside its own `Commit`, and waits in an idle state listed in `Definition.Joins`. The key is the waiting state; the value is the state the parent advances to once, after every child is final, even when they finish concurrently. The join edge (key to value) must be declared.

```go
// parent definition
Idles: []workflow.State{"waiting"},
Joins: map[workflow.State]workflow.State{"waiting": "merged"},
Transitions: []workflow.Transition[*Batch, pgx.Tx]{
    {To: "ready"},
    {From: "ready", To: "waiting", Commit: steps.fanOut},
    {From: "waiting", To: "merged", Commit: steps.saveMerged},
    // ...
},

func (o *steps) fanOut(ctx context.Context, tx pgx.Tx, b *Batch) error {
    items := make([]*Item, 0, len(b.Payload.Ids))
    for _, id := range b.Payload.Ids {
        items = append(items, &Item{ID: b.ID + "/" + id, Payload: itemData{Ref: id}})
    }
    return o.items.StartChildren(ctx, tx, b.ID, items...) // items is the child definition's Store
}
```

The children and the parent's move into the join state commit together; the driver runs the children as ordinary entities. A parent with no children joins at once. A child key that already exists is an `ErrConflict`. Children are workflows of their own, with their own definition, store and `Register`.

**Don't:** poll children from the parent, count them yourself, or start them outside the parent's `Commit`.

## Error decisions and results

`OnError` chooses a decision; it does not persist status itself. The default policy fails unretriable errors or exhausted attempts and otherwise returns Retry advice. Retry/Yield preserve the current state; Fail takes the declared edge to Failed and records the cause; Move takes a declared edge and lets `Run` continue; Drop returns `NoTransition` without an error. A Move during `Advance` is invalid because Advance never continues into another transition. Fail/Move persistence uses the runner's bounded detached context; a conflict with another run yields rather than overwriting it.

Configure retry on the transition, not the definition: `Retry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: time.Second}` with `CountsAttempt: true`; `Claim` persists the count before `Do`. A zero `MaxAttempts` fails immediately under the default policy. Attempts reset to zero on every move except the one into Failed. The driver re-runs a retrying entity after the advised `RetryAfter`, and after `DriverConfig.Backoff` when an error carries no advice; it never runs an entity before its `next_run_at`.

Always inspect both `Result` and `error`. A successfully recorded Fail returns `Outcome: Final` **and the original cause error**. Retry returns `Waiting` plus the cause and `RetryAfter`; Yield wraps `ErrYield`; Drop is `NoTransition` with nil error, so nil error alone does not prove success. `Start` returns `Advanced` or `Existing`; `Advance` returns `Advanced` on a successful edge; `Run` can stop at `Idle`, `Final`, `NoTransition` or `Waiting`. Do not swallow invalid-definition, ambiguous-transition, conflict or transition-limit errors as completion.

Every transition runs inside a `workflow.transition` span (leanflow `log.Span`), logged with the definition, entity, `from` and `to`. Read the log, not a tracer, to follow an entity.

## Test the contract

Test the real workflow through the server and PostgreSQL ([Testing](testing.md)): duplicate Start, initial commit, idle Run, one-edge Advance and payload, replay after a Do or Commit failure, atomic rollback of Commit writes with status, stale conflicts, retry exhaustion, cancellation, fan-out and join, and recovery after a restart. Callback-only mocks cannot prove atomicity or recovery.
