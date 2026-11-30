# BALANCEADOR + WAF: la única puerta pública.

resource "aws_lb" "app" {
  # checkov:skip=CKV_AWS_91:access logs del ALB fuera de alcance (costo de S3)
  # checkov:skip=CKV_AWS_150:sin proteccion contra borrado para poder destruir el laboratorio
  # checkov:skip=CKV2_AWS_20:sin redireccion a HTTPS porque no hay certificado ACM
  # checkov:skip=CKV2_AWS_76:el WAF si incluye AWSManagedRulesKnownBadInputsRuleSet; Checkov no lo resuelve por el count
  name               = var.project_name
  load_balancer_type = "application"
  internal           = false
  security_groups    = [aws_security_group.alb.id]
  subnets            = aws_subnet.public[*].id

  # Descarta cabeceras HTTP malformadas (mitiga HTTP request smuggling).
  drop_invalid_header_fields = true
}

resource "aws_lb_target_group" "app" {
  # checkov:skip=CKV_AWS_378:TLS termina en el ALB; el trafico ALB-tarea queda dentro de la VPC
  name        = var.project_name
  port        = 8080
  protocol    = "HTTP"
  vpc_id      = aws_vpc.main.id
  target_type = "ip"

  health_check {
    path                = "/health"
    matcher             = "200"
    interval            = 15
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  deregistration_delay = 15
}

resource "aws_lb_listener" "http" {
  # checkov:skip=CKV_AWS_2:HTTP porque no hay dominio; en produccion seria HTTPS 443 con ACM
  # checkov:skip=CKV_AWS_103:no aplica TLS sin listener HTTPS
  load_balancer_arn = aws_lb.app.arn
  port              = 80
  protocol          = "HTTP"

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.app.arn
  }
}

# ---------- WAF ----------
# Reglas administradas por AWS (OWASP comunes y entradas maliciosas conocidas) + límite de peticiones por IP.
resource "aws_wafv2_web_acl" "app" {
  # checkov:skip=CKV2_AWS_31:logging del WAF fuera de alcance; las metricas quedan en CloudWatch
  count = var.enable_waf ? 1 : 0
  name  = var.project_name
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  rule {
    name     = "aws-common-rules"
    priority = 1
    override_action {
      none {}
    }
    statement {
      managed_rule_group_statement {
        vendor_name = "AWS"
        name        = "AWSManagedRulesCommonRuleSet"
      }
    }
    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "common-rules"
      sampled_requests_enabled   = true
    }
  }

  rule {
    name     = "aws-known-bad-inputs"
    priority = 2
    override_action {
      none {}
    }
    statement {
      managed_rule_group_statement {
        vendor_name = "AWS"
        name        = "AWSManagedRulesKnownBadInputsRuleSet" # incluye firmas de Log4Shell
      }
    }
    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "known-bad-inputs"
      sampled_requests_enabled   = true
    }
  }

  rule {
    name     = "rate-limit-per-ip"
    priority = 3
    action {
      block {}
    }
    statement {
      rate_based_statement {
        limit              = 300 # peticiones por IP en 5 minutos
        aggregate_key_type = "IP"
      }
    }
    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "rate-limit"
      sampled_requests_enabled   = true
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = true
    metric_name                = var.project_name
    sampled_requests_enabled   = true
  }
}

resource "aws_wafv2_web_acl_association" "app" {
  count        = var.enable_waf ? 1 : 0
  resource_arn = aws_lb.app.arn
  web_acl_arn  = aws_wafv2_web_acl.app[0].arn
}

output "app_url" {
  description = "Guárdalo en GitHub como variable APP_URL (lo usa el DAST)"
  value       = "http://${aws_lb.app.dns_name}"
}

output "ecr_repository_url" {
  value = aws_ecr_repository.app.repository_url
}

output "api_key_secret_name" {
  value = aws_secretsmanager_secret.api_key.name
}
