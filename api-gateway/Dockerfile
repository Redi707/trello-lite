FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy dependencies
COPY go.mod ./
RUN go mod download

# Copy source
COPY . .

# Build binary
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o api-gateway main.go

FROM alpine:3.19

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/api-gateway .

EXPOSE 8080

CMD ["./api-gateway"]
