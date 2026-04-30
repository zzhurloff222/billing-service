FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build -ldflags "-s -w" -o /billing-service ./cmd/billing/main.go


FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /billing-service /usr/local/bin/billing-service

EXPOSE 8080 9090

ENTRYPOINT ["billing-service"]
