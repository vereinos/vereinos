# Image of the chat module. Build context is the repository root:
#   docker build -f modules/chat/Dockerfile -t codeberg.org/oerm/vereinos-chat:2026.10.0 .
# The build image is pinned like GO_IMAGE in scripts/release.
FROM docker.io/library/golang:1.27@sha256:f20d83a83e18dbd2a4714b8ffd4b30b287b6243962dd75608e86abcc63ba4efc AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY modules/chat ./modules/chat
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o /out/vos-chat ./modules/chat/cmd/vos-chat \
 && mkdir -m 0700 /out/data

FROM scratch
COPY --from=build /out/vos-chat /vos-chat
# A new volume takes owner and mode of /data from the image.
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
ENV GOMEMLIMIT=64MiB
EXPOSE 8080
ENTRYPOINT ["/vos-chat"]
