# envs/sandbox

An ephemeral environment: every module call here is configured so that
`terraform destroy` always fully tears down everything, on the first
try — `force_destroy`, `skip_final_snapshot`, `deletion_protection =
false`, short retention, everywhere. Never apply this configuration
against a target that should outlive a `make sandbox-destroy` (see the
root `Makefile`).

```sh
cp backend.hcl.example backend.hcl       # fill in, then:
terraform init -backend-config=backend.hcl
cp terraform.tfvars.example terraform.tfvars  # fill in, then:
terraform plan
```

This repository never runs `terraform apply` itself — see the root
README's "what's deliberately not here" and
[ADR 0004](../../../docs/adr/0004-compute-strategy.md).
