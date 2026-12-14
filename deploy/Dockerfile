# Stage 1: Build React + Tailwind PWA into backend/webdist/dist
FROM node:24-alpine AS web-builder
RUN corepack enable
WORKDIR /app/web
COPY web/package.json web/pnpm-lock.yaml* ./
RUN pnpm install --frozen-lockfile || pnpm install
COPY web/ ./
RUN mkdir -p /app/backend/webdist/dist
RUN pnpm build

# Stage 2: Build static Go binary with embedded SPA
FROM golang:1.24-alpine AS go-builder
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum* ./
RUN go mod download
COPY backend/ ./
COPY --from=web-builder /app/backend/webdist/dist ./webdist/dist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /focus-note ./cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /focus-note /app/focus-note
RUN mkdir -p /app/data

ENV PORT=3456
ENV HOST=0.0.0.0
ENV DB_PATH=/app/data/focus-note.db

EXPOSE 3456
VOLUME ["/app/data"]

CMD ["/app/focus-note"]
