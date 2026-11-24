# Image of the module Spenden. Build from the root of the repository, the
# context needs go.mod and go.sum there:
#   docker build -f modules/spenden/Dockerfile -t vereinos-spenden .
# Dockerfile.dockerignore keeps the context to what the build needs. The
# module has no web UI yet (S4a), so there is no web stage.
# The build image is pinned by digest, so a moved tag cannot change the
# image unnoticed. To update it: docker pull <image:tag>, then
#   docker image inspect <image:tag> --format '{{index .RepoDigests 0}}'

# The build image is pinned like GO_IMAGE in scripts/release. The stage
# runs on the build machine; Go cross-compiles for the target, so a
# multi-arch build needs no emulation (scripts/release).
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27@sha256:f20d83a83e18dbd2a4714b8ffd4b30b287b6243962dd75608e86abcc63ba4efc AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
COPY go.mod go.sum ./
# The shared token checks and data key of the SDK; tests and test data stay out
# (Dockerfile.dockerignore).
COPY sdk/vosauth ./sdk/vosauth
COPY sdk/vosdatakey ./sdk/vosdatakey
COPY modules/spenden ./modules/spenden
ARG TARGETARCH
RUN GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -buildid=" -o /out/spenden ./modules/spenden/cmd/spenden
RUN mkdir -m 0700 /out/data
# Licence texts of the Go modules in the image, from the module cache
# (packaging/notices, docs/installation.md).
COPY packaging/notices ./packaging/notices
RUN go run ./packaging/notices -platforms linux/$TARGETARCH go ./modules/spenden/cmd/spenden >/out/LICENSE-3RD-PARTY
# CycloneDX SBOM of the program (packaging/sbom), in the image like the
# licence texts. Version and time come from the build, e.g.
#   --build-arg VERSION=2026.11.2 --build-arg SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
# scripts/release takes the last commit on the paths in Dockerfile.inputs.
ARG VERSION=dev
ARG SOURCE_DATE_EPOCH=0
COPY packaging/sbom ./packaging/sbom
RUN go run ./packaging/sbom -name vos-spenden -version "$VERSION" -time "$SOURCE_DATE_EPOCH" go /out/spenden >/out/sbom.cdx.json

FROM scratch
COPY --from=build /out/spenden /spenden
# The supervisor mounts the volume of the module at /data; 65532 must be
# able to write there.
COPY --from=build --chown=65532:65532 /out/data /data
COPY LICENSE /LICENSE
COPY modules/spenden/NOTICE /NOTICE
COPY --from=build /out/LICENSE-3RD-PARTY /LICENSE-3RD-PARTY
COPY --from=build /out/sbom.cdx.json /sbom.cdx.json
USER 65532:65532
ENV GOMEMLIMIT=32MiB SPENDEN_ADDR=:8080 SPENDEN_DATA=/data
EXPOSE 8080
ENTRYPOINT ["/spenden"]
