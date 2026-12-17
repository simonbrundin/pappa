# syntax=docker/dockerfile:1
#
# Mailagenten - AI-tjänsten som läser och sorterar mail.
#
#   docker build -t mailagent:latest src/go
#
# Klienten lyssnar på HTTP-API:t (/api/v1) och MCP-endpointen (/mcp).
# I klustret körs den som deploymenten `mailagent`, se
# environments/base/mailagent-deployment.yaml.

# =============================================================================
# Build
# =============================================================================
FROM golang:1.23-alpine AS builder

WORKDIR /build

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o mailagent .

# =============================================================================
# Runtime
# =============================================================================
FROM alpine:3.19

LABEL org.opencontainers.image.source="https://github.com/simonbrundin/pappa"

# Chromium behövs för att logga in på webbplatser som ligger bakom en
# bot-skydd (t.ex. Clira) - en ren HTTP-klient släpps inte igenom.
RUN apk add --no-cache ca-certificates tzdata chromium nss freetype harfbuzz ttf-freefont

WORKDIR /app
COPY --from=builder /build/mailagent /app/mailagent
COPY --from=builder /build/config/config.yaml /app/config/config.yaml
# Reglerna ligger normalt på en volym (se environments/base). Den här filen
# är reserven som används för att fylla en tom volym första gången.
COPY --from=builder /build/rules.md /app/rules.default.md

# OAuth-token och övrigt tillstånd cachas här. I klustret sätts
# XDG_CACHE_HOME till state-volymen (se
# environments/base/mailagent-deployment.yaml) så att inloggningen
# överlever att podden skapas om.
ENV XDG_CACHE_HOME=/cache
ENV HOME=/root
# Chromium behöver en egen hemkatalog för profilen (cookies, session).
ENV CHROME_HOME=/root/.config

EXPOSE 8401 8402

# ENTRYPOINT + CMD: deploymenten skickar in flaggor via `args`, vilket
# ersätter CMD men läggs till ENTRYPOINT.
ENTRYPOINT ["/app/mailagent"]
CMD []
