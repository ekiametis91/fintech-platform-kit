# compute-cluster

An ECS cluster whose default capacity is a small, autoscaled EC2 fleet
— see [ADR 0004](../../../docs/adr/0004-compute-strategy.md) for why
that is the default instead of Fargate or EKS.

**AWS reference implementation:** ECS, with an EC2-backed capacity
provider (managed scaling, managed termination protection) as the
default, and `var.enable_fargate` adding `FARGATE`/`FARGATE_SPOT` as
additional capacity providers on the same cluster without disturbing
the default — a service opts into Fargate per-task, the cluster itself
doesn't have to choose one or the other.

This module creates the cluster and its EC2 fleet, not a specific
service or task definition — those belong to the service being
deployed (see `services/example-orders` for a service this kit
actually runs, even though its own Dockerfile/task definition aren't
wired into these Terraform modules in this version — see the root
README's "what's deliberately not here").

**Alternative implementation:** this module's interface
(`cluster_name`, `capacity_provider_name`, `instance_security_group_id`
out) is ECS-specific by nature — a GKE or EKS port would reasonably
look structurally different (a node pool and an IAM role mapping
instead of a capacity provider), which is exactly why ADR 0004 treats
that as a bigger step than swapping EC2 for Fargate.
