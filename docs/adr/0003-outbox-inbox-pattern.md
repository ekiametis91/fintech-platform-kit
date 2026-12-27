# ADR 0003: Transactional outbox and inbox instead of dual writes

## Status

Accepted.

## Context

A service that writes a business row to its database and then
publishes an event about it (to a queue, a webhook, another service)
has two writes that are not atomic with each other. If the process
crashes, the broker is unreachable, or the publish call times out
after the broker actually received it, the database and the event
stream disagree — either an event never arrives for a row that exists,
or an event arrives for a row that was rolled back. Retrying the
publish blindly on failure risks the opposite problem: the same event
delivered twice.

## Decision

**Outbox (outbound events).** A use case never publishes directly. It
writes the event row in the *same database transaction* as the
business row it describes, via `pkg/events.OutboxWriter.Write(ctx, tx,
event)` — the `tx` parameter is the same transaction handle the
business write uses. A separate relay process (not included as a
polished component in this kit — the pattern is what's being
demonstrated, not a production relay implementation) periodically calls
`OutboxRelay.FetchUnpublished`, publishes each event to the real
broker, and calls `MarkPublished`. The business row and its event can
never disagree, because they were one write. The relay can crash
mid-batch and safely retry — `FetchUnpublished`/`MarkPublished` are
separate calls specifically so a publish failure doesn't lose the row.

**Inbox (inbound events).** A consumer of an at-least-once delivery
system *will* see redelivery — that is what "at least once" means, not
an edge case. Before acting on an event, a consumer checks
`InboxStore.AlreadyProcessed(ctx, tx, consumerName, eventID)`; if true,
it skips the event. After acting, in the *same transaction* as the side
effect, it calls `MarkProcessed`. The dedupe key is `(consumerName,
eventID)`, not just `eventID` — one event can legitimately be consumed
once by each of several independent consumers.

Both ports take `tx any` rather than a concrete driver type, so
`pkg/events` has no dependency on any particular database driver — an
adapter (Postgres via pgx, in this kit's demo an in-memory map) owns
what `tx` actually is.

## Consequences

- No dual-write bug is possible by construction: the event and the row
  it describes are written together, or not at all.
- A consumer's business logic and its "have I seen this before" check
  are also atomic with each other, closing the same class of bug on
  the inbound side.
- The cost: every outbox/inbox-guarded write needs a real transaction
  spanning both the business table and the outbox/inbox table — a
  schema design constraint, not just a library you import.
