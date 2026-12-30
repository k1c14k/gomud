# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gomud ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gomud-admin ./cmd/admin

FROM alpine:3.21
RUN addgroup -g 10001 -S gomud && adduser -u 10001 -S -G gomud gomud \
    && mkdir -p /mudlib /data \
    && chown -R gomud:gomud /mudlib /data

COPY --from=builder /out/gomud /usr/local/bin/gomud
COPY --from=builder /out/gomud-admin /usr/local/bin/gomud-admin
COPY --chown=gomud:gomud mudlib /mudlib

USER gomud
WORKDIR /app
EXPOSE 2323
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/gomud"]
CMD ["--host", "0.0.0.0", "--port", "2323", "--mudlib", "/mudlib", "--data", "/data"]
