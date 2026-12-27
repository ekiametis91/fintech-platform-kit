# edge-waf

A Web ACL combining AWS managed rule groups with a rate-based rule,
optionally associated to a regional resource.

**This module is a documented alternative, not this kit's default** —
same note as `dns-zone`: the reference platform behind this kit runs
its WAF on Cloudflare, ahead of AWS entirely, and neither environment
in `infra/terraform/envs` instantiates this module by default.

**AWS reference implementation:** WAFv2. Note `var.scope`'s comment: a
`CLOUDFRONT`-scoped Web ACL must be created in `us-east-1` regardless
of where the protected distribution lives — the caller passes an
aliased `aws.us_east_1` provider to this module's call in that case,
this module does not do it for you (a module cannot force its own
provider region on a scope that sometimes needs a different one than
the rest of the environment).
