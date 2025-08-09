# Build stage (uses vendored deps; no network or tidy needed)
FROM golang:1.23 AS builder
WORKDIR /app

# Use the vendored modules
ENV GOFLAGS="-mod=vendor" GOTOOLCHAIN=local

# Copy module files and vendor dir first (cache-friendly)
COPY go.mod ./
COPY go.sum ./
COPY vendor ./vendor

# Copy source
COPY . ./

# Build
RUN go build -o recipes-api .

# Final stage (small runtime)
FROM gcr.io/distroless/base-debian12
WORKDIR /app
COPY --from=builder /app/recipes-api .
ENV RECIPES_API_PORT=9000
EXPOSE 9000
ENTRYPOINT ["/app/recipes-api"]

