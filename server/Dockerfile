# syntax=docker/dockerfile:1.7
#
# Multi-stage build for the Wedding RSVP service.
# Stage 1: build the SPA (web/dist).
# Stage 2: copy dist/ into server/staticfs/dist/ and build the Go binary.
# Stage 3: run on distroless static nonroot.
#
# The build context is the repo root (see scripts/deploy.sh).

# --- stage 1: build the SPA ---
FROM node:24-alpine AS web-builder
# Build-time Vite env vars. Compose passes these from the host .env so the
# SPA's `import.meta.env.VITE_*` literals are inlined into the bundle.
# Re-run `docker compose build` whenever these change.
ARG VITE_GOOGLE_CLIENT_ID=""
ARG VITE_API_BASE=""
ENV VITE_GOOGLE_CLIENT_ID=$VITE_GOOGLE_CLIENT_ID
ENV VITE_API_BASE=$VITE_API_BASE
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- stage 2: build the Go binary with the SPA embedded ---
FROM golang:1.26-alpine AS server-builder
WORKDIR /src
COPY server/go.mod server/go.sum ./server/
WORKDIR /src/server
RUN go mod download
COPY server/ ./
# Overlay the freshly built SPA where //go:embed expects it. The placeholder
# index.html shipped with the repo is overwritten by the real dist/index.html.
# FA3: the embed source (staticfs/embed.go) lives one directory ABOVE the
# embedded tree, so it cannot itself be served by the SPA fallback.
COPY --from=web-builder /web/dist/ ./staticfs/dist/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server .

# --- stage 3: minimal runtime ---
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=server-builder /out/server /app/server
USER nonroot:nonroot
EXPOSE 8080
ENV PORT=8080
ENTRYPOINT ["/app/server"]
