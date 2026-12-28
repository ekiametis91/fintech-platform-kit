terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# search-index: a VPC-attached search cluster for a CQRS read model
# (services/wallet-ledger/internal/adapters/outbound/elasticsearch is
# the one consumer in this kit). Unlike every other module here, this
# one is opt-in at the environment level — see envs/sandbox and
# envs/prod's own var.enable_search_index — because a project built on
# this kit that has no use for CQRS should never pay for this
# cluster's instances just because the module exists. See ADR 0008.
#
# AWS reference implementation: OpenSearch Service (the fork Elastic's
# license change left as AWS's own managed offering — functionally
# what services/wallet-ledger's adapter already speaks, since it talks
# plain HTTP/REST, not a vendored client tied to one distribution).
#
# Alternative implementation: MongoDB Atlas, or AWS DocumentDB
# (Mongo-compatible), behind a new ports.TransactionSearchRepository
# adapter — see that port's own doc comment and this kit's root README
# for the swap.
resource "aws_security_group" "this" {
  name        = "${var.name}-search"
  description = "Allows HTTPS (443) from this environment's compute security groups only."
  vpc_id      = var.vpc_id
  tags        = var.tags
}

resource "aws_security_group_rule" "ingress" {
  for_each = toset(var.allowed_security_group_ids)

  type                     = "ingress"
  from_port                = 443
  to_port                  = 443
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

resource "aws_opensearch_domain" "this" {
  domain_name    = var.name
  engine_version = var.engine_version

  cluster_config {
    instance_type            = var.instance_type
    instance_count           = var.instance_count
    zone_awareness_enabled   = var.instance_count > 1
    dedicated_master_enabled = false

    dynamic "zone_awareness_config" {
      for_each = var.instance_count > 1 ? [1] : []
      content {
        availability_zone_count = min(var.instance_count, length(var.subnet_ids))
      }
    }
  }

  # Exactly one subnet per AZ, matching cluster_config above: one
  # subnet total with zone awareness off, or min(instance_count,
  # available AZs) subnets with it on — OpenSearch rejects any other
  # subnet count for a given zone-awareness setting.
  vpc_options {
    subnet_ids         = var.instance_count > 1 ? slice(var.subnet_ids, 0, min(var.instance_count, length(var.subnet_ids))) : [var.subnet_ids[0]]
    security_group_ids = [aws_security_group.this.id]
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp3"
    volume_size = var.volume_size_gb
  }

  encrypt_at_rest {
    enabled = true
  }

  node_to_node_encryption {
    enabled = true
  }

  domain_endpoint_options {
    enforce_https       = true
    tls_security_policy = "Policy-Min-TLS-1-2-2019-07"
  }

  # Fine-grained access control is opt-in and off by default: a
  # sandbox reachable only from inside the VPC (the security group
  # above) is a defensible baseline, same reasoning distributed-cache's
  # var.auth_token doc comment gives for its own default. When
  # enabled, master_user_password should come from this kit's
  # secrets-store module, never a literal in a .tfvars file.
  advanced_security_options {
    enabled                        = var.enable_fine_grained_access_control
    internal_user_database_enabled = var.enable_fine_grained_access_control

    dynamic "master_user_options" {
      for_each = var.enable_fine_grained_access_control ? [1] : []
      content {
        master_user_name     = var.master_username
        master_user_password = var.master_user_password
      }
    }
  }

  tags = var.tags
}
