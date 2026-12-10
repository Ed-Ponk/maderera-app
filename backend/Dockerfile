# backend/Dockerfile
# Multi-stage build para la API y servicio de migraciones de Maderera San Judas Tadeo

# -----------------------------------------------------------------------------
# Stage 1: Build
# -----------------------------------------------------------------------------
FROM golang:1.26.11-alpine AS builder

WORKDIR /src

# Instalar dependencias de compilación mínimas
RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Compilar binario estático optimizado sin CGO
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /maderera-api ./cmd/api

# -----------------------------------------------------------------------------
# Stage 2: Imagen mínima de ejecución en producción
# -----------------------------------------------------------------------------
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /maderera-api /app/maderera-api

USER appuser

EXPOSE 8080

ENTRYPOINT ["/app/maderera-api"]
