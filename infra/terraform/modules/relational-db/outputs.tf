output "endpoint" {
  description = "Connection endpoint, `host:port`."
  value       = aws_db_instance.this.endpoint
}

output "port" {
  description = "Postgres port."
  value       = aws_db_instance.this.port
}

output "db_instance_id" {
  description = "The RDS instance identifier."
  value       = aws_db_instance.this.id
}

output "security_group_id" {
  description = "The security group guarding this instance — grant another security group ingress to it via allowed_security_group_ids, never by editing this one directly."
  value       = aws_security_group.this.id
}

output "master_user_secret_arn" {
  description = "ARN of the Secrets Manager secret AWS created for the master password. Never a plaintext password output."
  value       = aws_db_instance.this.master_user_secret[0].secret_arn
}
