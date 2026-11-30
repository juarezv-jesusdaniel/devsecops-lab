# REGISTRY DE IMÁGENES

resource "aws_ecr_repository" "app" {
  name = var.project_name

  # Inmutable: un tag (el SHA del commit) siempre apunta a la misma imagen. Nadie puede
  # sobrescribir una imagen ya desplegada con otra distinta.
  image_tag_mutability = "IMMUTABLE"

  # Segunda capa de escaneo, del lado de AWS, además de Trivy en el pipeline.
  image_scanning_configuration {
    scan_on_push = true
  }

  encryption_configuration {
    encryption_type = "KMS"
    kms_key         = aws_kms_key.main.arn
  }

  force_delete = true # solo para poder destruir el laboratorio sin borrar imágenes a mano
}

# Conserva las últimas 15 imágenes: controla costo y reduce imágenes viejas con CVE.
resource "aws_ecr_lifecycle_policy" "app" {
  repository = aws_ecr_repository.app.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Conservar las ultimas 15 imagenes"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 15
      }
      action = { type = "expire" }
    }]
  })
}
