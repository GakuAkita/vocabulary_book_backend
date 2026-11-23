ARG GO_VERSION=1.27

# ---- Build stage ----
FROM golang:${GO_VERSION}-trixie AS build
WORKDIR /usr/src/app
COPY . .
CMD ["go", "run", "./cmd/server"]