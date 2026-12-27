# dns-zone

A hosted zone and its records.

**This module is a documented alternative, not this kit's default.**
The reference platform behind this kit keeps DNS on Cloudflare
(proxied, for its edge WAF and DDoS protection ahead of anything
AWS-side) and never migrated to Route53. Neither environment in
`infra/terraform/envs` instantiates this module by default — see the
root README's "what's deliberately not here" and this kit's sibling
compute decision in
[ADR 0004](../../../docs/adr/0004-compute-strategy.md) for the same
shape of decision made the other way.

**AWS reference implementation:** Route53.

**What's actually in production for the platform this kit is drawn
from:** Cloudflare, managed outside Terraform entirely (via
Cloudflare's own dashboard/API) — not reproduced here because it is
not an AWS resource and this kit's Terraform only speaks AWS.
