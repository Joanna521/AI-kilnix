# syntax=docker/dockerfile:1

# ---------- 1. 构建前端 ----------
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---------- 2. 编译 Go 服务端（纯静态，无 CGO） ----------
FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kilnix ./cmd/server

# ---------- 3. 运行镜像 ----------
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S kilnix \
    && adduser -S -G kilnix kilnix

WORKDIR /app
COPY --from=server /out/kilnix /usr/local/bin/kilnix
COPY --from=web /src/web/dist /app/web/dist
COPY config.yaml /app/config.yaml
RUN mkdir -p /app/data /app/workspace && chown -R kilnix:kilnix /app

USER kilnix
ENV GIN_MODE=release \
    TZ=Asia/Shanghai
EXPOSE 8080
VOLUME ["/app/data", "/app/workspace"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/health >/dev/null || exit 1

ENTRYPOINT ["kilnix"]
CMD ["-config", "/app/config.yaml", "-addr", ":8080", "-db", "/app/data/kilnix.db", "-workspace", "/app/workspace", "-web", "/app/web/dist"]
