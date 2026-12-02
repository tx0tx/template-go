# syntax=docker/dockerfile:1

# Build on the build platform and cross-compile, so a multi-arch image does not
# run the compiler under emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown

RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -trimpath \
        -ldflags="-s -w -X github.com/tx0tx/template-go/internal/version.version=${VERSION} -X github.com/tx0tx/template-go/internal/version.commit=${COMMIT}" \
        -o /out/app ./cmd/template-go

# A distroless static image: no shell, no package manager, runs as non-root.
FROM cgr.dev/chainguard/static:latest@sha256:599c3cd7597b84aa149c4282beecc8c6d4e1cb5c95dc8d982e70cd0a2a9147a2

COPY --from=build /out/app /app

EXPOSE 8080
USER 65532:65532

ENTRYPOINT ["/app"]
CMD ["serve"]
