# BOOTSTRAP: lo que tiene que existir ANTES de que el pipeline pueda hacer algo.
#   1. Bucket S3 para el state de Terraform (cifrado, versionado, privado).
#   2. Proveedor OIDC de GitHub en IAM: AWS confía en los tokens que emite GitHub Actions.
#   3. Rol de despliegue que SOLO tu repo, desde main o el environment production, puede asumir.
# Se aplica una sola vez, a mano, con tu usuario administrador. Su state queda local.

terraform {
  required_version = ">= 1.10"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0, < 7.0"
    }
  }
}

provider "aws" {
  region = var.aws_region
  default_tags {
    tags = { Project = "devsecops-lab", ManagedBy = "terraform" }
  }
}

variable "aws_region" {
  type    = string
  default = "us-east-1"
}

variable "github_owner" {
  description = "Tu usuario u organización de GitHub"
  type        = string
}

variable "github_repository" {
  description = "Nombre del repositorio"
  type        = string
  default     = "devsecops-lab"
}

# GitHub incluye IDs numéricos inmutables en el claim "sub" del token OIDC.
# Obtenlos con: gh api repos/<owner>/<repo> --jq '.owner.id, .id'
variable "github_owner_id" {
  description = "ID numérico del dueño del repo en GitHub"
  type        = string
}

variable "github_repository_id" {
  description = "ID numérico del repositorio en GitHub"
  type        = string
}

data "aws_caller_identity" "current" {}

locals {
  account_id       = data.aws_caller_identity.current.account_id
  project_name     = "devsecops-lab"
  state_bucket     = "${local.project_name}-tfstate-${local.account_id}"
  github_repo_path = "${var.github_owner}/${var.github_repository}"
  # Formato del sub con IDs inmutables: repo:<owner>@<owner_id>/<repo>@<repo_id>:...
  # Si alguien borra y recrea un repo con el mismo nombre, el ID cambia y no puede asumir el rol.
  github_subject = "repo:${var.github_owner}@${var.github_owner_id}/${var.github_repository}@${var.github_repository_id}"
}

# ---------- 1. Bucket del state ----------
resource "aws_s3_bucket" "terraform_state" {
  # checkov:skip=CKV_AWS_144:replicacion entre regiones no aplica a un laboratorio
  # checkov:skip=CKV_AWS_18:access logging del bucket de state fuera de alcance
  # checkov:skip=CKV2_AWS_62:notificaciones de eventos no aplican
  # checkov:skip=CKV_AWS_145:se usa SSE-S3 (AES256) para no pagar una llave KMS extra
  bucket = local.state_bucket
}

resource "aws_s3_bucket_versioning" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id
  versioning_configuration {
    status = "Enabled" # permite recuperar un state corrupto o borrado
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_public_access_block" "terraform_state" {
  bucket                  = aws_s3_bucket.terraform_state.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "terraform_state" {
  bucket = aws_s3_bucket.terraform_state.id
  rule {
    id     = "expirar-versiones-viejas"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days = 90
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }
}

# ---------- 2. OIDC de GitHub ----------
resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  # AWS ya valida el certificado de GitHub con su propia CA; el thumbprint se conserva por compatibilidad.
  thumbprint_list = ["6938fd4d98bab03faadb97b34396831e3780aea1"]
}

# ---------- 3. Rol de despliegue ----------
data "aws_iam_policy_document" "github_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    # La condición clave: sin ella, CUALQUIER repo de GitHub podría asumir tu rol.
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values = [
        "${local.github_subject}:ref:refs/heads/main",
        "${local.github_subject}:environment:production",
      ]
    }
  }
}

resource "aws_iam_role" "github_deploy" {
  name                 = "${local.project_name}-github-deploy"
  assume_role_policy   = data.aws_iam_policy_document.github_trust.json
  max_session_duration = 3600
}

# Mínimo privilegio: solo lo que el pipeline hace, solo sobre los recursos de este proyecto.
data "aws_iam_policy_document" "github_deploy_permissions" {
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"] # esta acción no admite un recurso específico
  }

  statement {
    sid = "EcrPushPull"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:BatchGetImage",
      "ecr:CompleteLayerUpload",
      "ecr:DescribeImages",
      "ecr:GetDownloadUrlForLayer",
      "ecr:InitiateLayerUpload",
      "ecr:PutImage",
      "ecr:UploadLayerPart",
    ]
    resources = ["arn:aws:ecr:${var.aws_region}:${local.account_id}:repository/${local.project_name}"]
  }

  statement {
    sid       = "EcsDeploy"
    actions   = ["ecs:DescribeTaskDefinition", "ecs:RegisterTaskDefinition"]
    resources = ["*"] # estas acciones no admiten restricción por recurso
  }

  statement {
    sid       = "EcsUpdateService"
    actions   = ["ecs:UpdateService", "ecs:DescribeServices"]
    resources = ["arn:aws:ecs:${var.aws_region}:${local.account_id}:service/${local.project_name}/${local.project_name}"]
  }

  # Al registrar la task definition, el pipeline "entrega" los roles de la tarea a ECS.
  statement {
    sid     = "PassTaskRoles"
    actions = ["iam:PassRole"]
    resources = [
      "arn:aws:iam::${local.account_id}:role/${local.project_name}-task-execution",
      "arn:aws:iam::${local.account_id}:role/${local.project_name}-task",
    ]
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["ecs-tasks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy" "github_deploy" {
  name   = "deploy-permissions"
  role   = aws_iam_role.github_deploy.id
  policy = data.aws_iam_policy_document.github_deploy_permissions.json
}

output "state_bucket_name" {
  value = aws_s3_bucket.terraform_state.bucket
}

output "github_deploy_role_arn" {
  description = "Guárdalo en GitHub como secret AWS_DEPLOY_ROLE_ARN"
  value       = aws_iam_role.github_deploy.arn
}