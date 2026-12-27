terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }

  # No backend block here, deliberately: this configuration creates the
  # backend every other environment uses. It is applied once per
  # account (or per organization, if every environment shares one
  # state bucket), with local state, by whoever bootstraps a new
  # account — not by CI, not routinely. Its own state file is small
  # enough, and changes rarely enough, to keep somewhere safe by hand
  # (and ideally imported into this same bucket as a one-time manual
  # step right after the first apply).
}

provider "aws" {
  region = var.region
}

resource "aws_s3_bucket" "terraform_state" {
  bucket        = "${var.project_name}-terraform-state"
  force_destroy = false
  tags          = var.tags
}

resource "aws_s3_bucket_versioning" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "aws:kms"
    }
    bucket_key_enabled = true
  }
}

resource "aws_s3_bucket_public_access_block" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Every environment's state key is prefixed by its own name inside this
# one bucket (see envs/sandbox and envs/prod's backend blocks) — one
# bucket, disjoint keys, rather than one bucket per environment, so a
# new ephemeral sandbox environment never needs its own bootstrap step.
resource "aws_dynamodb_table" "terraform_lock" {
  name         = "${var.project_name}-terraform-lock"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "LockID"

  attribute {
    name = "LockID"
    type = "S"
  }

  tags = var.tags
}
