terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }

  # Partial configuration: bucket/key/region/dynamodb_table are supplied
  # at `terraform init -backend-config=backend.hcl` time (see
  # backend.hcl.example), not hardcoded here, because this same file is
  # shared by every sandbox instance this environment ever stands up —
  # only the key (via a per-instance backend.hcl) differs between them.
  backend "s3" {}
}

provider "aws" {
  region = var.region
}
