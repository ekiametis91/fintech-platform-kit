output "secret_arns" {
  description = "Map from secret key (as given in var.secrets) to its ARN."
  value       = { for k, s in aws_secretsmanager_secret.this : k => s.arn }
}

output "kms_key_arn" {
  description = "The CMK used to encrypt every secret this module created."
  value       = aws_kms_key.this.arn
}

output "read_access_policy_json" {
  description = "An IAM policy document (JSON) granting read access to exactly these secrets and the key that encrypts them — attach it to a compute role, never grant broader secretsmanager:* access."
  value       = data.aws_iam_policy_document.read_access.json
}
