# syntax=docker/dockerfile:1.6

FROM golang:1.24 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o reviewer-service ./cmd/reviewer-service

FROM alpine:3.20 AS runner

RUN adduser -D -u 65532 reviewer

WORKDIR /app

COPY --from=builder /app/reviewer-service /app/reviewer-service
COPY config/docker.yaml /app/config/docker.yaml

ENV CONFIG_PATH=/app/config/docker.yaml

USER reviewer

EXPOSE 8080

ENTRYPOINT ["/app/reviewer-service"]
