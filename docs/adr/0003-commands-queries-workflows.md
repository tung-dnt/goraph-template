# 0003. Commands and queries are one layer; workflows orchestrate

Status: accepted

- **Context:** A domain that puts a service, use-case or operation layer over its commands and queries gets a package that only
  forwards calls, and two places to put one business rule. A plain create or update has no use for a state machine either: it is one
  action, and one transaction. The first version of this template sent every mutation, CRUD included, through a workflow.
- **Decision:**
  - A **command** implements one business action that may write; a **query** implements one that only reads. Together they are the
    one processing layer of a domain (`internal/<domain>/commands` and `queries`). An action takes `context.Context`, domain values
    and `*db.Queries`, and answers with domain values and domain errors. It may hold validation, several SQL statements and local
    helpers: statement count does not make a workflow.
  - A command may call a query for a supporting read; a query never calls a command. There is no operations, service or use-case
    package. Adapters call an action (or a workflow) directly, and call only one.
  - A **workflow** (`internal/<domain>/workflows`, on leanflow) composes independently meaningful actions with persistent stages, an
    external wait or approval, retries or recovery. It sets the transaction around the actions it runs, and supplies them a
    transaction-bound `*db.Queries`.
  - goraph judges these edges and the file ownership (`just graph`); `just lint` forbids `init` and package-level variables in
    `commands` and `queries`.
- **Amends:** the earlier rule that every mutation is a workflow. A mutation is a workflow only when it orchestrates.
- **Why:** One place for the business rule of an action, no forwarding layer to read through, and durable state machines only where
  a crash between steps needs one. See goraph's
  [ADR 0015](https://github.com/tung-dnt/goraph/blob/main/docs/adr/0015-single-processing-layer.md).
- **Limits:** goraph does not check that independent actions are composed only by workflows: a command that calls another command
  in the same package passes. Review for it.
- **Revisit if:** an action needs a transaction over several statements, and a hand-written function in the repository is not enough.
