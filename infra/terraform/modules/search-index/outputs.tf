output "endpoint" {
  description = "The domain's VPC endpoint — pass as ELASTICSEARCH_URL (prefixed with https://) to services/wallet-ledger's cmd/api and cmd/projector."
  value       = aws_opensearch_domain.this.endpoint
}

output "security_group_id" {
  description = "The security group guarding this cluster."
  value       = aws_security_group.this.id
}

output "domain_arn" {
  description = "The domain's ARN, for an IAM policy granting access to it."
  value       = aws_opensearch_domain.this.arn
}
