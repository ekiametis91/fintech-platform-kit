terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# dns-zone: a hosted zone plus whatever records you pass in.
#
# This module is a documented alternative, not this kit's default: the
# reference platform this kit's authors actually run keeps DNS on
# Cloudflare (proxied, for its WAF and DDoS protection at the edge,
# ahead of anything AWS-side) and never migrated to Route53. This
# module exists so that decision is a real, working alternative on the
# record, not just a sentence in an ADR — see ADR 0004's sibling
# decision on compute for the same "documented but not taken" shape.
resource "aws_route53_zone" "this" {
  count = var.create_zone ? 1 : 0

  name    = var.domain_name
  comment = var.comment
  tags    = var.tags
}

resource "aws_route53_record" "this" {
  for_each = { for r in var.records : "${r.name}-${r.type}" => r }

  zone_id = var.create_zone ? aws_route53_zone.this[0].zone_id : var.existing_zone_id
  name    = each.value.name
  type    = each.value.type
  ttl     = each.value.ttl
  records = each.value.records
}
