# distributed-cache

A Redis-API-compatible store, reachable only from the security groups
you name — the backend `pkg/concurrency/redislock` needs.

**AWS reference implementation:** ElastiCache running the Valkey
engine (Redis-API-compatible, open-source), TLS in transit and
encryption at rest always on. `var.auth_token` is optional (see
`variables.tf`'s comment): this module's default posture is network
isolation plus TLS, not an AUTH token, because ElastiCache has no
equivalent of RDS's `manage_master_user_password` — a token here would
either be a literal secret in a `.tfvars` file (exactly what this kit
avoids everywhere else) or need a two-step apply (create the token in
secrets-store, then pass it in here), which is a legitimate
defense-in-depth upgrade a real environment should make, just not this
module's default.

**Alternative implementation:** Memorystore for Redis or Azure Cache
for Redis, behind the same contract.
