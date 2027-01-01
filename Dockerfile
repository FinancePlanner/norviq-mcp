# Build
FROM golang:1.27.5 AS build
WORKDIR /src
COPY --link go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download
COPY --link . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/norviq-mcp ./cmd/norviq-mcp

# Runtime
FROM gcr.io/distroless/static-debian12:nonroot
COPY --link --from=build /out/norviq-mcp /norviq-mcp
EXPOSE 8087 9090
USER nonroot:nonroot
ENTRYPOINT ["/norviq-mcp"]
