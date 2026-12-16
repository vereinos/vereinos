# Image of the test core of the browser check (scripts/browsercheck,
# docs/browserpruefung.md). A test tool: never part of a release. Build from
# the root of the repository:
#   docker build -f core/cmd/vos-testcore/Dockerfile -t vereinos-browsercheck/testcore .
# The build images are the pinned ones of modules/imkerei/Dockerfile.

# The top bar and the module menu (web/topbar), served as /sdk/topbar.v1.js
# and /sdk/nav.v1.js like the core does.
FROM docker.io/library/node:22-alpine@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402 AS web
WORKDIR /src/web
ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0 CI=1
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml web/.npmrc ./
COPY web/ui/package.json ./ui/
COPY web/app/package.json ./app/
COPY web/topbar/package.json ./topbar/
COPY modules/chat/web/package.json ../modules/chat/web/
COPY modules/imkerei/web/package.json ../modules/imkerei/web/
COPY web/e2e/package.json ./e2e/
RUN pnpm install --frozen-lockfile --filter "@vereinos/topbar..."
COPY web/ui/src ./ui/src
COPY web/topbar/vite.config.ts web/topbar/tsconfig.json ./topbar/
COPY web/topbar/src ./topbar/src
# Writes to /src/core/internal/webui/static/sdk (see web/topbar/vite.config.ts).
RUN pnpm --filter @vereinos/topbar build

FROM golang:1-alpine@sha256:d530cf60723abf1ffae0cd16bb546b379ec0550d2f3815e5b16ed69dbc00fba4 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false
COPY go.mod go.sum ./
# The root go.mod replaces the SDK module by ./sdk, so the build needs its go.mod.
COPY sdk/go.mod sdk/LICENSE ./sdk/
COPY core ./core
RUN go build -trimpath -ldflags="-s -w" -o /out/vos-testcore ./core/cmd/vos-testcore

FROM scratch
COPY --from=build /out/vos-testcore /vos-testcore
COPY --from=web /src/core/internal/webui/static/sdk/topbar.v1.js /sdk/topbar.v1.js
COPY --from=web /src/core/internal/webui/static/sdk/nav.v1.js /sdk/nav.v1.js
COPY sdk/testdata/group /group
COPY sdk/testdata/selfservice /selfservice
COPY LICENSE /LICENSE
USER 65532:65532
ENTRYPOINT ["/vos-testcore"]
