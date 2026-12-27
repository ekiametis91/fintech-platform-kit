terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# distributed-cache: a Redis-compatible store, reachable only from the
# security groups you name, with encryption in transit and at rest on
# by default — this is what backs pkg/concurrency/redislock, so a lock
# that leaks the AUTH token or travels in plaintext would defeat the
# whole point of the lock.
#
# AWS reference implementation: ElastiCache (Valkey engine — AWS's
# Redis-API-compatible, open-source fork, the modern default for new
# ElastiCache clusters). A single replication group with
# var.replica_count read replicas; redislock itself only ever talks to
# the primary endpoint, since a lock token read from a replica could be
# stale.
resource "aws_elasticache_subnet_group" "this" {
  name       = var.name
  subnet_ids = var.subnet_ids
  tags       = var.tags
}

resource "aws_security_group" "this" {
  name        = "${var.name}-cache"
  description = "Allows Redis (6379) from this environment's compute security groups only."
  vpc_id      = var.vpc_id
  tags        = var.tags
}

resource "aws_security_group_rule" "ingress" {
  for_each = toset(var.allowed_security_group_ids)

  type                     = "ingress"
  from_port                = 6379
  to_port                  = 6379
  protocol                 = "tcp"
  security_group_id        = aws_security_group.this.id
  source_security_group_id = each.value
}

resource "aws_security_group_rule" "egress_all" {
  type              = "egress"
  from_port         = 0
  to_port           = 0
  protocol          = "-1"
  security_group_id = aws_security_group.this.id
  cidr_blocks       = ["0.0.0.0/0"]
}

resource "aws_elasticache_replication_group" "this" {
  replication_group_id = var.name
  description          = "${var.name} distributed cache / lock backend"

  engine         = "valkey"
  engine_version = var.engine_version
  node_type      = var.node_type

  num_cache_clusters = 1 + var.replica_count

  subnet_group_name  = aws_elasticache_subnet_group.this.name
  security_group_ids = [aws_security_group.this.id]

  at_rest_encryption_enabled = true
  transit_encryption_enabled = true
  auth_token                 = var.auth_token
  auth_token_update_strategy = var.auth_token == null ? null : "ROTATE"

  automatic_failover_enabled = var.replica_count > 0
  apply_immediately          = var.apply_immediately

  tags = var.tags
}
