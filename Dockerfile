FROM node:22-alpine AS web

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26.5-alpine AS build

WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/webdist/dist ./webdist/dist
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/bin-erp ./cmd/bin-erp

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata openssh-client \
    && addgroup -S -g 10001 binerp \
    && adduser -S -D -H -u 10001 -G binerp -h /data binerp \
    && mkdir -p /data \
    && chown binerp:binerp /data

COPY --from=build /out/bin-erp /usr/local/bin/bin-erp

ENV HOME=/data \
    HTTP_ADDR=0.0.0.0:8080 \
    DB_PATH=/data/binerp.db \
    PROFILE_KEY_PATH=/data/profile.key

WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080
USER binerp

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/bin-erp"]
