# devsecops-lab

API de transferencias en Go desplegada en AWS ECS Fargate, con un pipeline DevSecOps completo en GitHub Actions.

## Qué incluye

| Capa | Herramienta | Dónde |
| --- | --- | --- |
| Secretos en el código | gitleaks | `ci.yml` |
| Pruebas + cobertura mínima 80% | go test | `ci.yml` |
| SAST | gosec, CodeQL | `ci.yml`, `codeql.yml` |
| SCA | govulncheck, Trivy fs, Dependabot | `ci.yml`, `dependabot.yml` |
| IaC y Dockerfile | Checkov, Hadolint | `ci.yml` |
| Imagen | Trivy image, SBOM (Syft), firma (cosign) | `cd.yml` |
| Despliegue | OIDC a AWS, ECR inmutable, ECS con rollback automático | `cd.yml`, `terraform/` |
| DAST | OWASP ZAP baseline | `cd.yml` |
| Runtime | WAF, Secrets Manager, KMS, CloudWatch, VPC Flow Logs | `terraform/app` |

## Estructura

```
cmd/api/            punto de entrada, timeouts, apagado ordenado
internal/transfer/  lógica de negocio (validaciones), sin HTTP
internal/httpapi/   rutas, API key, cabeceras de seguridad, logs
terraform/bootstrap bucket de state, OIDC de GitHub, rol de despliegue
terraform/app       VPC, ECR, ECS, ALB, WAF, KMS, Secrets Manager
.github/workflows   ci.yml, codeql.yml, cd.yml
```

## Probar en local

```bash
go test -race -cover ./...
API_KEY=demo go run ./cmd/api
curl localhost:8080/health
curl -X POST localhost:8080/api/v1/transfers -H 'X-API-Key: demo' \
  -d '{"sourceAccount":"1234567890","destinationAccount":"0987654321","amountInCents":15000}'
```

Antes de subirlo, reemplaza `juarezv-jesusdaniel` en `go.mod` y en los imports, y `TU_ACCOUNT_ID` en `terraform/app/versions.tf`.

El paso a paso completo está en la guía del laboratorio.

**Costo aproximado:** ALB + Fargate + WAF + KMS rondan 1 USD al día. Destruye todo al terminar con `terraform destroy`.
