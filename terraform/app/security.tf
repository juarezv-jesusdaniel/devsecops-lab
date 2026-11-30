# CIFRADO Y SECRETOS

# Una llave KMS administrada por ti cifra logs, imágenes y el secreto.
# Con rotación anual automática. La política dice quién puede usarla.
resource "aws_kms_key" "main" {
  description             = "${var.project_name}: logs, ECR y Secrets Manager"
  enable_key_rotation     = true
  deletion_window_in_days = 7
  policy                  = data.aws_iam_policy_document.kms.json
}

resource "aws_kms_alias" "main" {
  name          = "alias/${var.project_name}"
  target_key_id = aws_kms_key.main.key_id
}

data "aws_iam_policy_document" "kms" {
  # checkov:skip=CKV_AWS_111:en una key policy, resource * significa la propia llave
  # checkov:skip=CKV_AWS_356:en una key policy, resource * significa la propia llave
  # checkov:skip=CKV_AWS_109:la cuenta debe administrar la llave para no perder acceso a ella
  # La cuenta administra la llave (sin esto podrías quedarte sin acceso a ella).
  statement {
    sid       = "AccountAdministration"
    actions   = ["kms:*"]
    resources = ["*"]
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::${local.account_id}:root"]
    }
  }

  # CloudWatch Logs necesita permiso explícito para cifrar con la llave.
  statement {
    sid = "AllowCloudWatchLogs"
    actions = [
      "kms:Encrypt*",
      "kms:Decrypt*",
      "kms:ReEncrypt*",
      "kms:GenerateDataKey*",
      "kms:Describe*",
    ]
    resources = ["*"]
    principals {
      type        = "Service"
      identifiers = ["logs.${var.aws_region}.amazonaws.com"]
    }
    condition {
      test     = "ArnLike"
      variable = "kms:EncryptionContext:aws:logs:arn"
      values   = ["arn:aws:logs:${var.aws_region}:${local.account_id}:log-group:*"]
    }
  }
}

# El secreto se crea VACÍO. El valor lo cargas tú con la CLI (ver la guía, paso 7),
# así la API key nunca queda escrita en el código ni en el state de Terraform.
resource "aws_secretsmanager_secret" "api_key" {
  # checkov:skip=CKV2_AWS_57:la rotacion automatica requiere una Lambda; fuera de alcance
  name                    = "${var.project_name}/api-key"
  description             = "API key que protege /api/v1"
  kms_key_id              = aws_kms_key.main.arn
  recovery_window_in_days = 7
}
