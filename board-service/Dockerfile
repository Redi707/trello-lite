FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy dependencies
COPY go.mod ./
RUN go mod download

# Copy source
COPY . .

# Build binary
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o board-service main.go

FROM alpine:3.19

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/board-service .

EXPOSE 8082

CMD ["./board-service"]
