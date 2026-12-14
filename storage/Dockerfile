# gosidian-storage: remote stores as sources of gosidian's IN folders,
# read with rclone in the process.
# Compiled on the build platform for the target one (amd64, arm64): Go
# needs no emulation; the final stage runs only apk and the check of the
# binary.
# Go's patch release by name, on the Alpine of the final stage
# (golang:1.27-alpine moves the day one is out, and with 1.27.5 to
# Alpine 3.25); Dependabot moves it after its two weeks.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY scripts/licenses.sh ./scripts/
# The platform BuildKit builds for, declared without a value: a default
# wins over it, and up to 0.2.5 the arm64 image held the amd64 binary. The
# legacy builder leaves them empty, and Go builds for its own platform.
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
# timetzdata: the time zones inside the binary, for an image without tzdata.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -tags timetzdata \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/gosidian-storage . \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH sh scripts/licenses.sh /out/licenses

FROM alpine:3.24
# The base's packages at their latest fixes: an image tag lags the Alpine
# repository (on 2026-11-20 alpine:3.24 still had zlib 1.3.2-r1, the repository 1.4-r0).
RUN apk upgrade --no-cache
ARG VERSION=dev
ARG REVISION=
LABEL org.opencontainers.image.title="gosidian-storage" \
      org.opencontainers.image.description="Remote stores (WebDAV, S3, Google Drive, local folders) as sources of gosidian's IN folders" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/storage" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/gosidian-storage /usr/local/bin/gosidian-storage
# The binary is for the image's platform: the machine in its ELF header
# (x86-64 3e00, aarch64 b700) against apk's architecture.
RUN m=$(od -An -tx1 -j18 -N2 /usr/local/bin/gosidian-storage | tr -d ' \n') a=$(apk --print-arch) \
 && case "$a:$m" in x86_64:3e00|aarch64:b700) ;; *) echo "gosidian-storage is not built for $a ($m)"; exit 1 ;; esac
# The licenses of Go and of the modules in the binary, and what they are.
COPY --from=build /out/licenses /licenses
COPY THIRD_PARTY_NOTICES.md /licenses/
# HOME for rclone, which may look for a cache there; the container can run
# read-only with a tmpfs on /tmp.
ENV HOME=/tmp
USER 65532:65532
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/gosidian-storage", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/gosidian-storage"]
