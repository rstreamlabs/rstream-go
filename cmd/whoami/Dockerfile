# See LICENSE file in the project root for license information.

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build

WORKDIR /src
COPY main.go .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /whoami main.go

FROM scratch
LABEL org.opencontainers.image.title="rstream whoami" \
      org.opencontainers.image.description="Inspect an HTTP request through an rstream tunnel" \
      org.opencontainers.image.source="https://github.com/rstreamlabs/rstream-go" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /whoami /whoami
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/whoami"]
