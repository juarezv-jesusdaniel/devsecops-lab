terraform {
  required_version = ">= 1.10"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0, < 7.0"
    }
  }

  # State remoto en el bucket que creó bootstrap. use_lockfile evita que dos personas
  # (o dos pipelines) apliquen al mismo tiempo. Cambia el bucket por el output de bootstrap.
  backend "s3" {
    bucket       = "devsecops-lab-tfstate-TU_ACCOUNT_ID"
    key          = "app/terraform.tfstate"
    region       = "us-east-1"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = var.aws_region
  default_tags {
    tags = { Project = var.project_name, ManagedBy = "terraform" }
  }
}

variable "aws_region" {
  type    = string
  default = "us-east-1"
}

variable "project_name" {
  type    = string
  default = "devsecops-lab"
}

variable "enable_waf" {
  description = "WAF cuesta alrededor de 5-10 USD al mes. Ponlo en false si solo quieres probar el pipeline."
  type        = bool
  default     = true
}

data "aws_caller_identity" "current" {}
data "aws_availability_zones" "available" {
  # checkov:skip=CKV_AWS_394:se toman explicitamente las dos primeras zonas con slice()
  state = "available"
}

locals {
  account_id = data.aws_caller_identity.current.account_id
  azs        = slice(data.aws_availability_zones.available.names, 0, 2)
}
