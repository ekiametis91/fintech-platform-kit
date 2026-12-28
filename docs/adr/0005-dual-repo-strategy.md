# ADR 0005: A public golden-path kit, and a private platform repo that consumes it

## Status

Accepted.

## Context

A real product's backend accumulates two kinds of code: patterns that
would be useful to any fintech-adjacent Go service (money handling,
resilience primitives, the outbox pattern, auth), and the product's
own business rules, pricing, legal text, infrastructure identifiers
and customer data shapes, none of which should ever be public. Mixing
them in one repository means every decision about what's safe to open
up has to be made file by file, forever, under time pressure — which
is exactly how a secret leaks.

## Decision

Two repositories, with a one-way dependency:

- **This repo** (`fintech-platform-kit`, public, MIT-licensed) holds
  only generic, reusable code: the `pkg/*` libraries, one demonstration
  service (`services/example-orders`, a deliberately fictional domain),
  Terraform modules with neutral names, and documentation. It contains
  zero references to any specific product, no real pricing, no real
  cloud account IDs or ARNs, no customer data shapes. Every example
  uses invented data.
- **The private platform repo** imports this kit's `pkg/*` packages (as
  real Go module dependencies once this repo has tags, or via a
  `replace` directive during early development) and builds the actual
  product on top of them: its own domains, its own Terraform
  environments wired to its own AWS account, its own secrets.
- Change flows one way: a pattern proven useful in the private repo can
  be *generalized and contributed back* here, stripped of anything
  product-specific. Nothing flows the other way — this repo never
  imports, embeds, or references the private one.

## Consequences

- A contribution to this repo, or a reviewer reading it, never needs to
  check whether a given file is safe to be public — the repo's existence
  is the check.
- The private repo's own CLAUDE.md-equivalent guidance states the
  converse rule explicitly: nothing proprietary is ever committed to
  this public repo, even temporarily, even on a branch.
- The cost: a pattern has to be deliberately generalized (names
  changed, business logic stripped) before it can move from private to
  public — there is no way to "just push both at once" by design.
