# Runner of the browser check (scripts/browsercheck, docs/browserpruefung.md):
# Playwright with its browsers from the image, the flows of web/e2e and the
# locale files of the module surfaces and of the core (web/app). Build from
# the root of the repository:
#   docker build -f web/e2e/Dockerfile -t vereinos-browsercheck/runner .
# The tag of the image must match @playwright/test in web/e2e/package.json
# (1.64.1). mcr.microsoft.com/playwright:v1.64.1-noble as of 2026-10-31.
FROM mcr.microsoft.com/playwright:v1.64.1-noble@sha256:47b510dd9230bf0b9bfc9b20102241e577ea7a99334ab4c3ca19f19770e9b8ea
WORKDIR /src/web
ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0 CI=1 COREPACK_HOME=/opt/corepack
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml web/.npmrc ./
COPY web/ui/package.json ./ui/
COPY web/app/package.json ./app/
COPY web/topbar/package.json ./topbar/
COPY web/chat/package.json ./chat/
COPY web/imkerei/package.json ./imkerei/
COPY web/beitraege/package.json ./beitraege/
COPY web/spenden/package.json ./spenden/
COPY web/finanzen/package.json ./finanzen/
COPY web/e2e/package.json ./e2e/
RUN pnpm install --frozen-lockfile --filter "@vereinos/e2e..." \
	&& chmod -R a+rX /opt/corepack
# File by file, so no node_modules of the host comes along.
COPY web/e2e/playwright.config.ts web/e2e/allow.ts web/e2e/tsconfig.json ./e2e/
COPY web/e2e/src ./e2e/src
COPY web/e2e/flows ./e2e/flows
COPY web/imkerei/src/locales ./imkerei/src/locales
COPY web/beitraege/src/locales ./beitraege/src/locales
COPY web/spenden/src/locales ./spenden/src/locales
COPY web/finanzen/src/locales ./finanzen/src/locales
COPY web/chat/src/locales ./chat/src/locales
COPY web/topbar/src/locales ./topbar/src/locales
COPY web/app/src/locales ./app/src/locales
WORKDIR /src/web/e2e
# Chromium shows <input type="date"> in its own language, which comes from LANG
# (TT.MM.JJJJ); locale in playwright.config.ts sets only navigator.language and Intl.
ENV HOME=/tmp LANG=de_DE.UTF-8
ENTRYPOINT ["/src/web/e2e/node_modules/.bin/playwright", "test"]
