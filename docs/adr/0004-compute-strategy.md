# ADR 0004: Single-cluster ECS on EC2 as the default, Fargate/EKS as a documented scale-up path

## Status

Accepted.

## Context

A small or medium-traffic service does not need the operational
surface of a Kubernetes cluster, and does not need to pay Fargate's
per-task premium over a right-sized EC2 instance it already controls.
It does need: a managed way to run several containers with restarts,
rolling deploys, and log/metric shipping, without hand-rolling an init
system. Teams repeatedly over-provision for a scale they don't have
yet, because every infrastructure tutorial starts from "assume you're
Netflix."

## Decision

The default compute target in `infra/terraform/modules/compute-cluster`
is **ECS on a single (or small, autoscaled) pool of EC2 instances**,
with host networking — one cluster, one or a few task definitions,
straightforward to reason about and to right-size. This is the module
a service should reach for first.

**Fargate** (serverless ECS, no EC2 instances to patch) is the
documented scale-up path once a workload's traffic is bursty enough,
or its team small enough, that paying Fargate's premium is cheaper
than the EC2 fleet's operational cost. The module interface
(`compute-cluster`) is written so a consumer swaps the launch type
without changing how a service defines its task — the module's job is
to hide that choice from everything above it.

**EKS** is documented as a further, bigger step, for when a
organization is running enough distinct services that Kubernetes'
ecosystem (operators, service mesh, a shared ingress controller) pays
for its own complexity. It is not implemented in this kit's modules —
the ADR records the decision so a team doesn't have to rediscover the
trade-off, not because EKS is the "right" eventual answer for every
service.

## Consequences

- A service using `compute-cluster` can ship today on EC2-backed ECS
  without provisioning anything it doesn't need yet.
- The module's interface is the contract that makes switching launch
  types later a Terraform-variable change, not a rewrite — but that
  contract is only as good as this kit's test coverage of it, which
  (same honesty as everywhere else in this kit) has not been exercised
  against a real Fargate or EKS deployment.
- Nothing here should be read as "ECS-on-EC2 is correct for every
  workload" — it is correct for the workload this kit assumes until a
  concrete, measured reason says otherwise.
