output "zone_id" {
  description = "The hosted zone's id (the newly created one, or var.existing_zone_id when var.create_zone is false)."
  value       = var.create_zone ? aws_route53_zone.this[0].zone_id : var.existing_zone_id
}

output "name_servers" {
  description = "The zone's authoritative name servers — only populated when var.create_zone is true. Delegate the domain to these at the registrar to actually go live on this zone."
  value       = var.create_zone ? aws_route53_zone.this[0].name_servers : []
}
