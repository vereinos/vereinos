# Image of the example module. Build from the folder of your copy, after
# the replace in go.mod has given way to an SDK version (README.md):
#   docker build -t vereinos-beispiel .
# Inside the VereinOS repository it does not build: the replace points to
# ../../sdk, outside the build context.
#
# The build image is pinned by digest, so a moved tag cannot change the
# image unnoticed. To update it: docker pull <image:tag>, then
#   docker image inspect <image:tag> --format '{{index .RepoDigests 0}}'
# golang:1.27, the same digest as in modules/imkerei/Dockerfile.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27@sha256:f20d83a83e18dbd2a4714b8ffd4b30b287b6243962dd75608e86abcc63ba4efc AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
COPY go.mod go.sum ./
RUN go mod download
COPY manifest.go module.json ./
COPY cmd ./cmd
ARG TARGETARCH
RUN GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -buildid=" -o /out/beispiel ./cmd/beispiel
RUN mkdir -p /out/data

FROM scratch
COPY --from=build /out/beispiel /beispiel
# The supervisor mounts the volume of the module at /data
# ("database": "sqlite"); 65532 must be able to write there.
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
ENV GOMEMLIMIT=48MiB
EXPOSE 8080
ENTRYPOINT ["/beispiel"]
