FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy dependency manifests
COPY go.mod ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o web-service main.go

FROM alpine:3.19

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/web-service .
COPY --from=builder /app/templates ./templates
COPY --from=builder /app/static ./static

EXPOSE 8083

CMD ["./web-service"]
