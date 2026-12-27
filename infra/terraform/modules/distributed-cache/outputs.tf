output "primary_endpoint_address" {
  description = "The primary node's endpoint address — the only one redislock should ever connect to (see this module's main.tf comment on why)."
  value       = aws_elasticache_replication_group.this.primary_endpoint_address
}

output "port" {
  description = "Redis port."
  value       = aws_elasticache_replication_group.this.port
}

output "security_group_id" {
  description = "The security group guarding this cache."
  value       = aws_security_group.this.id
}
