# relational-db

A Postgres instance, reachable only from the security groups you name,
with a master password AWS itself generates and owns.

**AWS reference implementation:** RDS for PostgreSQL. The module takes
no stance on high availability beyond exposing `multi_az` as an
explicit toggle — the services in this kit get their correctness
guarantees (no lost writes, no double-applied events) from the
application layer (`pkg/events`' outbox/inbox, row locking), not from
the database topology. `multi_az` is purely about surviving an AZ
failure without a restore.

**Alternative implementation:** Cloud SQL for PostgreSQL or Azure
Database for PostgreSQL, behind the same variable/output contract. The
one AWS-specific convenience this module leans on —
`manage_master_user_password`, letting RDS own the master credential's
entire lifecycle in Secrets Manager so it never touches Terraform
state as plaintext — has an equivalent on both other clouds and should
be preserved in any port.
