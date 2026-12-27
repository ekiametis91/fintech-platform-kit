# secrets-store

One encrypted secret container per entry in `var.secrets`, and an IAM
policy document scoped to exactly those secrets — never a wildcard.

**AWS reference implementation:** Secrets Manager, with a dedicated
customer-managed KMS key (rotated automatically). This module never
sets a secret's *value* — only its container. The value is set out of
band, after `apply`, by whoever operates the real environment.

**Alternative implementation:** this kit's compute modules could
equally read from a cloud-agnostic secrets API (HashiCorp Vault, GCP
Secret Manager); the module's contract (`secrets` in, `secret_arns` /
`read_access_policy_json` out) is written to make that swap a module
rewrite, not a change to every service that consumes it.
