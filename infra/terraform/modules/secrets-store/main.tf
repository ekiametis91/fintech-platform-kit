terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# secrets-store: one managed secret per entry in var.secrets, encrypted
# with a customer-managed KMS key this module creates. Deliberately
# creates no aws_secretsmanager_secret_version — the actual secret
# value is never Terraform-managed, never typed into a .tf or .tfvars
# file, and never lands in state. It is set out of band (the AWS
# console, `aws secretsmanager put-secret-value`, or a CI step reading
# from this run's own secret store) by whoever operates the real
# environment, after this module creates the empty container for it.
#
# AWS reference implementation: Secrets Manager + a dedicated KMS CMK.
resource "aws_kms_key" "this" {
  description             = "CMK for ${var.name} secrets"
  deletion_window_in_days = var.kms_deletion_window_days
  enable_key_rotation     = true
  tags                    = var.tags
}

resource "aws_kms_alias" "this" {
  name          = "alias/${var.name}-secrets"
  target_key_id = aws_kms_key.this.key_id
}

resource "aws_secretsmanager_secret" "this" {
  for_each = var.secrets

  name        = "${var.name}/${each.key}"
  description = each.value.description
  kms_key_id  = aws_kms_key.this.arn

  recovery_window_in_days = var.recovery_window_days

  tags = var.tags
}

# A policy document a compute module's IAM role can attach, scoped to
# exactly the secrets this module created — never a wildcard "*" secret
# ARN, so adding an unrelated secret elsewhere in the account never
# silently grants this service access to it.
data "aws_iam_policy_document" "read_access" {
  statement {
    sid       = "ReadSecretValues"
    effect    = "Allow"
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [for s in aws_secretsmanager_secret.this : s.arn]
  }

  statement {
    sid       = "DecryptWithSecretsKey"
    effect    = "Allow"
    actions   = ["kms:Decrypt"]
    resources = [aws_kms_key.this.arn]
  }
}
