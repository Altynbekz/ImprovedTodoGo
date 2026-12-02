FROM golang:alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . . 
RUN CGO_ENABLED=0 go build -o /app/server ./cmd/api

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/assets ./assets
EXPOSE 8082
CMD [ "./server" ]