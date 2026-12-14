# build static Go binary
FROM golang:1.25-alpine AS builder

WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/simulastro_server ./cmd/server

# tiny alpine runtime with frontend assets
FROM alpine:3.20

WORKDIR /app
COPY --from=builder /app/simulastro_server /app/simulastro_server
COPY web/ /app/web

ENV WEB_DIR=/app/web
EXPOSE 8080 50051
CMD ["/app/simulastro_server"]