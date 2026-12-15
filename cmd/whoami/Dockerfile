# See LICENSE file in the project root for license information.

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build

WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -trimpath -o /whoami main.go

FROM scratch
COPY --from=build /whoami /whoami
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/whoami"]
