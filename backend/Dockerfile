ARG GO_VERSION=1.27

# ---- Dev stage ----
# Used by docker-compose.override.yml (target: dev). The source is bind-mounted over
# /usr/src/app there, so `go run` always uses your latest edits.
FROM golang:${GO_VERSION}-trixie AS dev
WORKDIR /usr/src/app
# Download modules before copying the source, so this layer stays cached
# until go.mod / go.sum change.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
CMD ["go", "run", "./cmd/server"]

# ---- Build stage ----
# Compile once into a single static binary (CGO off = no C libraries needed at runtime).
FROM dev AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ---- Runtime stage (prod, the default target) ----
# Only the binary: no Go toolchain, no shell. Includes CA certificates
# (needed for HTTPS calls to Google) and runs as a non-root user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
