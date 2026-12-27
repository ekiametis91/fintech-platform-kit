# envs/prod

Every protection `envs/sandbox` turns off is on here instead:
`deletion_protection = true`, real final snapshots, 14-day backup
retention, `multi_az = true`, no `force_destroy` anywhere. Compare this
directory's `main.tf` with sandbox's side by side — same modules, same
contract, deliberately different posture.

```sh
cp backend.hcl.example backend.hcl       # fill in, then:
terraform init -backend-config=backend.hcl
cp terraform.tfvars.example terraform.tfvars  # fill in, then:
terraform plan
```

This repository never runs `terraform apply` itself — see the root
README's "what's deliberately not here" and
[ADR 0004](../../../docs/adr/0004-compute-strategy.md).
