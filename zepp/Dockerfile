# gosidian-zepp: a Zepp or Amazfit watch's health and training data for
# gosidian, kept by ZeppBridge's command line and read through its MCP
# server. The server is Go, compiled on the build platform; the app's page
# is TypeScript, built here with Vite (its tests run first); ZeppBridge's
# two programs come from its release, checked against their SHA-256. They
# are built for x86-64 with glibc: the image is amd64 only.
FROM --platform=$BUILDPLATFORM node:24.22.3-alpine AS page
WORKDIR /w
COPY web/package.json web/package-lock.json ./
# No install scripts: none of the page's packages needs one.
RUN npm ci --no-audit --no-fund --ignore-scripts
COPY web/tsconfig.json web/vite.config.ts web/index.html ./
COPY web/src ./src
COPY web/scripts ./scripts
COPY web/test ./test
RUN npx vitest run && npm run build

# Go's patch release by name, on Alpine 3.24 as before
# (golang:1.27-alpine moves the day one is out, and with 1.27.5 to
# Alpine 3.25); Dependabot moves it after its two weeks.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY scripts/licenses.sh ./scripts/
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/gosidian-zepp . \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH sh scripts/licenses.sh /out/licenses

# ZeppBridge's tools: the release's zip, whose SHA-256 its SHA256SUMS.txt
# gives and GitHub's attestation of the release's build signs (checked when
# the version changes: gh attestation verify <zip> -R lingcang728/ZeppBridge).
FROM debian:trixie-slim AS zeppbridge
ARG ZEPPBRIDGE_VERSION=3.4.0
ARG ZEPPBRIDGE_SHA256=54dd1cfd67bc7bde88f4c06c1e48da99eb3b90a156dc1bac88d08b0ce9bb4a70
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl unzip \
 && curl -fsSL -o /tmp/tools.zip \
      "https://github.com/lingcang728/ZeppBridge/releases/download/v${ZEPPBRIDGE_VERSION}/zeppbridge-tools-${ZEPPBRIDGE_VERSION}-Linux-x64.zip" \
 && echo "${ZEPPBRIDGE_SHA256}  /tmp/tools.zip" | sha256sum -c - \
 && unzip -q /tmp/tools.zip zeppbridge-cli zeppbridge-mcp -d /out \
 && chmod 755 /out/zeppbridge-cli /out/zeppbridge-mcp

FROM debian:trixie-slim
# The base's packages at their latest fixes, and what ZeppBridge's programs
# need: the certificates of Zepp's HTTPS, libdbus (linked for the desktop's
# keyring, which a container never uses), the time zones of the library's
# local days.
RUN apt-get update \
 && apt-get upgrade -y \
 && apt-get install -y --no-install-recommends ca-certificates libdbus-1-3 tzdata \
 && rm -rf /var/lib/apt/lists/*
ARG VERSION=dev
ARG REVISION=
ARG ZEPPBRIDGE_VERSION=3.4.0
LABEL org.opencontainers.image.title="gosidian-zepp" \
      org.opencontainers.image.description="A Zepp or Amazfit watch's health and training data for gosidian, synced and read with ZeppBridge" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/zepp" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      io.github.lingcang728.zeppbridge.version="${ZEPPBRIDGE_VERSION}"
COPY --from=build /out/gosidian-zepp /usr/local/bin/gosidian-zepp
COPY --from=zeppbridge /out/zeppbridge-cli /out/zeppbridge-mcp /usr/local/bin/
COPY --from=page /w/dist /usr/share/gosidian-zepp/site
COPY --from=build /out/licenses /licenses/go-modules
COPY licenses/ THIRD_PARTY_NOTICES.md /licenses/
# The library (zepp.db, auth.json) is the one thing it writes: a volume,
# readable by the plugin's user alone.
RUN mkdir -m 700 /data && chown 65532:65532 /data
ENV ZEPPBRIDGE_DATA_DIR=/data
VOLUME ["/data"]
USER 65532:65532
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/gosidian-zepp", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/gosidian-zepp"]
