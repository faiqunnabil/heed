# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
ARG VERSION=dev
# `go mod tidy` is a no-op when go.mod/go.sum are committed and tidy (CI enforces that);
# on a fresh checkout it resolves the dependencies so Docker users need no local Go.
RUN go mod tidy \
 && CGO_ENABLED=0 go build -trimpath \
        -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/ubot ./cmd/ubot \
 && mkdir /out/data

# Distroless: no shell, no package manager, runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ubot /usr/local/bin/ubot
# The directory is created with the right owner so a fresh named volume is writable.
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV UBOT_DATA_DIR=/data
VOLUME ["/data"]
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/ubot"]
CMD ["serve"]
