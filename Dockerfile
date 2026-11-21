# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN go mod tidy \
 && CGO_ENABLED=0 go build -trimpath \
        -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/heed ./cmd/heed \
 && mkdir /out/data /out/keys

# Distroless, non-root runtime.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/heed /usr/local/bin/heed
# Pre-owned directories so fresh named volumes are writable.
COPY --from=build --chown=nonroot:nonroot /out/data /data
COPY --from=build --chown=nonroot:nonroot /out/keys /keys
ENV HEED_DATA_DIR=/data HEED_KEY_FILE=/keys/heed.key
VOLUME ["/data", "/keys"]
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/heed"]
CMD ["serve"]
