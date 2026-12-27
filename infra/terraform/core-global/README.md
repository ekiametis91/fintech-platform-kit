# core-global

The one Terraform state bucket and lock table every environment in
`infra/terraform/envs` points its own S3 backend block at (with a
disjoint `key` per environment — see `main.tf`'s comment on why this
is one bucket, not one per environment).

Applied once per account, by hand, with local state — not by CI. This
is the one configuration in this kit that legitimately has a
chicken-and-egg relationship with the backend it creates, so it has no
`backend` block of its own.
