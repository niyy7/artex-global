FROM golang:1.26.3-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/artex-safe-chat .
FROM alpine:3.22
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/artex-safe-chat /app/artex-safe-chat
COPY static /app/static
ENV PORT=10000
EXPOSE 10000
ENTRYPOINT ["/app/artex-safe-chat"]
