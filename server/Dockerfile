FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/kidstv-server ./cmd/kidstv

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/kidstv-server /usr/local/bin/kidstv-server
EXPOSE 8097
ENV KIDSTV_ADDR=:8097
ENV KIDSTV_DATA_DIR=/data
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/kidstv-server"]
