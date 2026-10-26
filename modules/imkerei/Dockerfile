# Image of the module Imkerei. Build from the root of the repository, the
# context needs go.mod and go.sum there:
#   docker build -f modules/imkerei/Dockerfile -t vereinos-imkerei .
# Dockerfile.dockerignore keeps the context to what the build needs.
FROM golang:1-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
COPY go.mod go.sum ./
COPY modules/imkerei ./modules/imkerei
RUN go build -trimpath -ldflags="-s -w" -o /out/imkerei ./modules/imkerei/cmd/imkerei \
	&& mkdir -p /out/data

FROM scratch
COPY --from=build /out/imkerei /imkerei
# The supervisor mounts the volume of the module at /data; 65532 must be
# able to write there.
COPY --from=build --chown=65532:65532 /out/data /data
COPY LICENSE /LICENSE
COPY modules/imkerei/NOTICE /NOTICE
USER 65532:65532
ENV GOMEMLIMIT=32MiB IMKEREI_ADDR=:8080 IMKEREI_DATA=/data
EXPOSE 8080
ENTRYPOINT ["/imkerei"]
