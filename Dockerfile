FROM node:22-alpine AS web-builder

WORKDIR /src
COPY package.json package-lock.json ./
COPY client/package.json ./client/package.json
RUN npm ci
COPY client ./client
RUN npm run build

FROM golang:1.23-alpine AS api-builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/admin-dock ./cmd/server

FROM alpine:3.21

RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /app/client/dist /data \
    && chown -R app:app /app /data

WORKDIR /app
COPY --from=api-builder /out/admin-dock /app/admin-dock
COPY --from=web-builder /src/client/dist /app/client/dist

ENV PORT=3000 \
    DATA_DIR=/data \
    STATIC_DIR=/app/client/dist

USER app
VOLUME ["/data"]
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O - http://127.0.0.1:3000/api/health || exit 1

CMD ["/app/admin-dock"]

