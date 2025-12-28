# products/Dockerfile
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Копируем исходный код
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o products-service

FROM alpine:latest
RUN apk --no-cache add ca-certificates curl

WORKDIR /root/
COPY --from=builder /app/products-service .

EXPOSE 8081
CMD ["./products-service"]