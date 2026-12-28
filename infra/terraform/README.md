# infra/terraform

Designed, `terraform fmt`/`terraform validate`-clean, **never applied
by this repository or its CI** — see the root README's "what's
deliberately not here" and
[ADR 0004](../../docs/adr/0004-compute-strategy.md).

```
core-global/        The Terraform state bucket + lock table every
                     environment's backend points at. Applied once per
                     account, by hand. See its own README.
envs/
  sandbox/           An ephemeral environment: every protection is off
                     (force_destroy, skip_final_snapshot, …) so
                     `terraform destroy` always fully tears down.
  prod/              The same modules, every protection on instead.
modules/
  compute-cluster/   ECS on an EC2 capacity provider by default,
                      Fargate available on the same cluster behind a
                      flag. ADR 0004.
  relational-db/     RDS Postgres, AWS-managed master password.
  distributed-cache/ ElastiCache (Valkey) — pkg/concurrency/redislock's
                      backend.
  object-storage/    A private, versioned, encrypted S3 bucket.
  event-bus/         A dedicated EventBridge bus.
  task-queue/        An SQS queue + its dead-letter queue.
  secrets-store/     Secrets Manager containers + a dedicated KMS CMK.
                      Never sets a secret's value.
  dns-zone/          Route53 — a documented alternative to this kit's
                      actual DNS (Cloudflare), not used by default.
  edge-waf/          WAFv2 — a documented alternative to this kit's
                      actual edge WAF (Cloudflare), not used by
                      default.
  search-index/      OpenSearch — wallet-ledger's CQRS read side.
                      Opt-in even where instantiated: envs/sandbox and
                      envs/prod only create it when
                      var.enable_search_index is true. ADR 0006/0008.
```

Every module takes `tags` and returns outputs an environment wires
into the next module (a compute cluster's security group id into a
database's `allowed_security_group_ids`, and so on) — see
`envs/sandbox/main.tf` or `envs/prod/main.tf` for that wiring end to
end.

## Validating without an AWS account

```sh
terraform fmt -check -recursive infra/terraform
cd infra/terraform/modules/<module> && terraform init -backend=false && terraform validate
```

`envs/sandbox` and `envs/prod` need real `vpc_id`/`subnet_ids` values
(see each one's `terraform.tfvars.example`) to `plan`, let alone
`apply` — this kit does not include a network module; bring your own
VPC.
