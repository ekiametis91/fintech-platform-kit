output "web_acl_id" {
  description = "The Web ACL's id."
  value       = aws_wafv2_web_acl.this.id
}

output "web_acl_arn" {
  description = "The Web ACL's ARN — a CLOUDFRONT distribution associates by passing this directly as its own web_acl_id argument, rather than through aws_wafv2_web_acl_association (which only supports REGIONAL)."
  value       = aws_wafv2_web_acl.this.arn
}
