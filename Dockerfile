# syntax=docker/dockerfile:1

# ---- Etapa 1: compilación ----
# En un entorno real fija la imagen por digest (@sha256:...) para que nadie te la cambie debajo.
FROM golang:1.27-alpine AS build
WORKDIR /src

# Primero solo go.mod/go.sum: Docker cachea las dependencias si el código cambia pero ellas no.
COPY go.mod ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

# Binario estático, sin símbolos de depuración ni rutas locales.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ---- Etapa 2: ejecución ----
# distroless: sin shell, sin gestor de paquetes, sin curl. Menos paquetes = menos CVE = menos superficie de ataque.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/api /app/api

# Usuario sin privilegios (UID 65532 en distroless). Nunca root.
USER nonroot:nonroot
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/app/api", "healthcheck"]

ENTRYPOINT ["/app/api"]
