output "state_bucket_name" {
  description = "Use this as `bucket` in every environment's S3 backend block."
  value       = aws_s3_bucket.terraform_state.id
}

output "lock_table_name" {
  description = "Use this as `dynamodb_table` in every environment's S3 backend block."
  value       = aws_dynamodb_table.terraform_lock.name
}
