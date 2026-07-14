FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy dependency manifests
COPY go.mod ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o notification-service main.go

FROM alpine:3.19

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/notification-service .

CMD ["./notification-service"]
