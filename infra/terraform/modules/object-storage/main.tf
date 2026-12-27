terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# object-storage: a versioned, encrypted, private-by-default bucket.
# AWS reference implementation: S3. A fork targeting another cloud
# swaps this module's internals for GCS/Azure Blob and keeps the same
# variables/outputs contract.
resource "aws_s3_bucket" "this" {
  bucket        = var.name
  force_destroy = var.force_destroy

  tags = var.tags
}

resource "aws_s3_bucket_versioning" "this" {
  bucket = aws_s3_bucket.this.id

  versioning_configuration {
    status = var.versioning_enabled ? "Enabled" : "Suspended"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "this" {
  bucket = aws_s3_bucket.this.id

  rule {
    apply_server_side_encryption_by_default {
      # sse_algorithm is "aws:kms" regardless of whether kms_master_key_id
      # is set: when it's null, AWS falls back to the account's default
      # aws/s3 managed key, still full KMS encryption, just not a CMK.
      sse_algorithm     = "aws:kms"
      kms_master_key_id = var.kms_key_arn
    }
    bucket_key_enabled = true
  }
}

# Public access is blocked unconditionally. A bucket meant to serve
# public content (e.g. a CDN origin) should sit behind CloudFront /
# edge-waf with origin access control, never behind a public bucket
# policy — so this module deliberately offers no toggle to disable it.
resource "aws_s3_bucket_public_access_block" "this" {
  bucket = aws_s3_bucket.this.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "this" {
  count = var.lifecycle_expiration_days == null ? 0 : 1

  bucket = aws_s3_bucket.this.id

  rule {
    id     = "expire-after-${var.lifecycle_expiration_days}-days"
    status = "Enabled"

    filter {}

    expiration {
      days = var.lifecycle_expiration_days
    }

    noncurrent_version_expiration {
      noncurrent_days = var.lifecycle_expiration_days
    }
  }
}
