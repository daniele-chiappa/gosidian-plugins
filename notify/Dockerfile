# gosidian-notify: a gosidian plugin that notifies the people and rooms of
# its preset on Telegram, ntfy and email, and takes their answer to a
# question back to the run. One Go binary, compiled on the build platform
# for the target one (the CI builds amd64): Telegram and ntfy are plain
# HTTPS, email the standard library's SMTP and MIME.
# Go's patch release by name, on the Alpine of the final stage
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
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/gosidian-notify . \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH sh scripts/licenses.sh /out/licenses

FROM alpine:3.24
# The base's packages at their latest fixes: an image tag lags the Alpine
# repository (on 2026-11-20 alpine:3.24 still had zlib 1.3.2-r1, the repository 1.4-r0).
RUN apk upgrade --no-cache
ARG VERSION=dev
ARG REVISION=
LABEL org.opencontainers.image.title="gosidian-notify" \
      org.opencontainers.image.description="A gosidian plugin that notifies the people and rooms of its preset on Telegram, ntfy and email, and takes their answer to a question back to the run" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/notify" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
# The plugin's user, notify (1000), as before; the state (held messages,
# open questions, the topics the bot made) lives in a volume of the
# user's. The plugin needs no privilege.
RUN addgroup -g 1000 notify \
 && adduser -D -H -u 1000 -G notify -s /sbin/nologin notify \
 && mkdir -p /var/lib/gosidian-notify /etc/gosidian-notify /licenses \
 && chown notify:notify /var/lib/gosidian-notify && chmod 700 /var/lib/gosidian-notify \
 && apk list --installed 2>/dev/null | sort > /licenses/PROGRAMS
COPY --from=build /out/gosidian-notify /usr/local/bin/gosidian-notify
# The licenses of Go and of the modules in the binary, and what they are.
COPY --from=build /out/licenses /licenses/go-modules
COPY THIRD_PARTY_NOTICES.md /licenses/
VOLUME /var/lib/gosidian-notify
USER 1000:1000
# 8000: MCP for gosidian (/mcp, /health). 8080: the reply page, for the
# people's browsers (/r/<token>, /health).
EXPOSE 8000 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/gosidian-notify", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/gosidian-notify"]
