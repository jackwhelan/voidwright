FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/voidwright-server ./cmd/voidwright-server

FROM alpine:3.21
RUN adduser -D -u 10001 voidwright && mkdir -p /data && chown voidwright:voidwright /data
USER voidwright
WORKDIR /app
COPY --from=builder /out/voidwright-server /app/voidwright-server
ENV PORT=8080 DB_DRIVER=sqlite DB_PATH=/data/voidwright.db WORLD_SEED=42077 TICK_HZ=15
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/app/voidwright-server"]
