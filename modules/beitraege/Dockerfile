# Image of the module Beiträge. Build from the root of the repository, the
# context needs go.mod and go.sum there:
#   docker build -f modules/beitraege/Dockerfile -t vereinos-beitraege .
# Dockerfile.dockerignore keeps the context to what the build needs.
# The build images are pinned by digest, so a moved tag cannot change the
# image unnoticed. To update one: docker pull <image:tag>, then
#   docker image inspect <image:tag> --format '{{index .RepoDigests 0}}'

# The web UI (modules/beitraege/web) with the workspace's lockfile; only the packages
# @vereinos/beitraege needs. node:22-alpine as of 2026-09-23, as for the chat
# and the Imkerei.
FROM --platform=$BUILDPLATFORM docker.io/library/node:22-alpine@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402 AS web
WORKDIR /src/web
ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0 CI=1
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml web/.npmrc ./
COPY web/ui/package.json ./ui/
COPY web/app/package.json ./app/
COPY web/topbar/package.json ./topbar/
COPY modules/chat/web/package.json ../modules/chat/web/
COPY modules/imkerei/web/package.json ../modules/imkerei/web/
COPY modules/beitraege/web/package.json ../modules/beitraege/web/
RUN pnpm install --frozen-lockfile --filter "@vereinos/beitraege..."
COPY web/ui/src ./ui/src
# File by file, so no node_modules of the host comes along, even where the
# builder ignores Dockerfile.dockerignore (the legacy builder).
COPY modules/beitraege/web/index.html modules/beitraege/web/vite.config.ts ../modules/beitraege/web/
COPY modules/beitraege/web/public ../modules/beitraege/web/public
COPY modules/beitraege/web/src ../modules/beitraege/web/src
# Writes to /src/modules/beitraege/internal/webui/static (see modules/beitraege/web/vite.config.ts).
RUN pnpm --filter @vereinos/beitraege build
# The production dependencies of the UI for LICENSE-3RD-PARTY (paths point
# into node_modules/.pnpm, which the build stage copies).
RUN pnpm list --prod --json --depth Infinity --filter @vereinos/beitraege >/src/npm-list.json

# The build image is pinned like GO_IMAGE in scripts/release. Both build
# stages run on the build machine; Go cross-compiles for the target, so a
# multi-arch build needs no emulation (scripts/release).
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27@sha256:f20d83a83e18dbd2a4714b8ffd4b30b287b6243962dd75608e86abcc63ba4efc AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
COPY go.mod go.sum ./
# The root go.mod replaces the SDK module by ./sdk, so every build needs its
# go.mod; the LICENSE goes along for packaging/notices.
COPY sdk/go.mod sdk/LICENSE ./sdk/
# The shared token checks and data key of the SDK; tests and test data
# stay out (Dockerfile.dockerignore).
COPY sdk/vosauth ./sdk/vosauth
COPY sdk/vosdatakey ./sdk/vosdatakey
COPY modules/beitraege ./modules/beitraege
# Only the fresh UI build, never one from the host.
RUN rm -rf ./modules/beitraege/internal/webui/static
COPY --from=web /src/modules/beitraege/internal/webui/static ./modules/beitraege/internal/webui/static
ARG TARGETARCH
RUN GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -buildid=" -o /out/beitraege ./modules/beitraege/cmd/beitraege
RUN mkdir -m 0700 /out/data
# Licence texts of the Go modules and npm packages in the image, from the
# module cache and node_modules (packaging/notices, docs/installation.md).
COPY packaging/notices ./packaging/notices
COPY --from=web /src/npm-list.json /src/npm-list.json
COPY --from=web /src/web/node_modules/.pnpm /src/web/node_modules/.pnpm
RUN go run ./packaging/notices -platforms linux/$TARGETARCH go ./modules/beitraege/cmd/beitraege npm /src/npm-list.json >/out/LICENSE-3RD-PARTY
# CycloneDX SBOM of the program and its UI (packaging/sbom), in the image
# like the licence texts. Version and time come from the build, e.g.
#   --build-arg VERSION=2026.11.3 --build-arg SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
# scripts/release takes the last commit on the paths in Dockerfile.inputs.
ARG VERSION=dev
ARG SOURCE_DATE_EPOCH=0
COPY packaging/sbom ./packaging/sbom
COPY --from=web /src/web/pnpm-lock.yaml /src/web/pnpm-lock.yaml
RUN go run ./packaging/sbom -name vos-beitraege -version "$VERSION" -time "$SOURCE_DATE_EPOCH" go /out/beitraege npm /src/npm-list.json -lock /src/web/pnpm-lock.yaml >/out/sbom.cdx.json

FROM scratch
COPY --from=build /out/beitraege /beitraege
# The supervisor mounts the volume of the module at /data; 65532 must be
# able to write there.
COPY --from=build --chown=65532:65532 /out/data /data
COPY LICENSE /LICENSE
COPY modules/beitraege/NOTICE /NOTICE
COPY --from=build /out/LICENSE-3RD-PARTY /LICENSE-3RD-PARTY
COPY --from=build /out/sbom.cdx.json /sbom.cdx.json
USER 65532:65532
ENV GOMEMLIMIT=32MiB BEITRAEGE_ADDR=:8080 BEITRAEGE_DATA=/data
EXPOSE 8080
ENTRYPOINT ["/beitraege"]
