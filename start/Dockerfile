# The start page: a small Go program that serves one HTML page of links, on a
# distroless static base, as a non-root user. README.md documents it.
#
# The build stage runs on the build platform and cross-compiles for the
# target, so nothing runs under emulation. go.sum pins every module it
# downloads.
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:136941523eae697a27517a6ecc060bdb3638096779dc6159a0760eb4f784a0cd AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go page.html.tmpl page.css example.yaml ./
# The tests run on the build platform, in CI and in every release build.
RUN go vet ./... && go test ./...
ARG TARGETOS
ARG TARGETARCH
# VERSION is shown in the page's footer. The Release workflow sets it to the
# release version, vX.Y.Z; any other build says dev.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/start .

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/start /start
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/start"]
