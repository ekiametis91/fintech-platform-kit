terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }

  # Partial configuration — see sandbox/versions.tf's comment. prod's
  # key is fixed ("prod/terraform.tfstate"), unlike sandbox's
  # per-instance key, because there is exactly one prod.
  backend "s3" {}
}

provider "aws" {
  region = var.region
}
